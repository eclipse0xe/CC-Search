// Package search provides full-text search over Claude Code and Cursor session
// JSONL files, using ripgrep when available and falling back to a pure-Go scan.
package search

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"cc-search/extract"
)

// Match represents a single search hit within a session record.
type Match struct {
	Source    string    // "claude" or "cursor"
	SessionID string
	FilePath  string
	Role      string    // "user" or "assistant"
	Snippet   string
	Timestamp time.Time // zero if unknown (Cursor has no timestamps)
}

var (
	rgOnce      sync.Once
	rgAvailable bool
)

// RipgrepAvailable reports whether the `rg` binary is on PATH (cached).
func RipgrepAvailable() bool {
	rgOnce.Do(func() {
		_, err := exec.LookPath("rg")
		rgAvailable = err == nil
	})
	return rgAvailable
}

// Deep performs a full-text search across the given root directories for the
// query, returning up to limit matches. Query terms are split on whitespace
// and ALL must be present (AND semantics), case-insensitive. Uses ripgrep
// (rg -F -i) when available, otherwise a pure-Go line scan fallback.
// `source` is "claude" or "cursor" and controls how each matching record is
// parsed and how SessionID is derived.
func Deep(query string, roots []string, source string, limit int) ([]Match, error) {
	terms := splitTerms(query)
	if len(terms) == 0 || limit <= 0 {
		return nil, nil
	}

	if RipgrepAvailable() {
		return deepRipgrep(terms, roots, source, limit)
	}
	return deepFallback(terms, roots, source, limit)
}

// splitTerms splits a query into lowercased, non-empty terms.
func splitTerms(query string) []string {
	raw := strings.Fields(query)
	terms := make([]string, 0, len(raw))
	for _, t := range raw {
		t = strings.ToLower(t)
		if t != "" {
			terms = append(terms, t)
		}
	}
	return terms
}

// deepRipgrep uses rg to find candidate lines, then re-verifies AND semantics
// across all terms (rg only matched the first term literally).
func deepRipgrep(terms []string, roots []string, source string, limit int) ([]Match, error) {
	// Use the first term as the rg fixed-string query; remaining terms are
	// verified after JSON parsing (AND semantics).
	args := []string{
		"-F", "-i",
		"--no-heading", "--line-number",
		"--glob", "*.jsonl",
		"--glob", "!**/subagents/**",
		terms[0],
	}
	args = append(args, roots...)

	cmd := exec.Command("rg", args...)
	out, err := cmd.Output()
	if err != nil {
		// rg exit code 1 means "no matches found" — not an error.
		if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
			return nil, nil
		}
		return nil, err
	}

	sessionHits := make(map[string]int)
	var matches []Match

	// Iterate output line by line. We split on '\n' manually rather than using
	// bufio.Scanner because a single matched JSONL record can exceed the
	// scanner's max token size (the "token too long" error).
	data := out
	for len(data) > 0 && len(matches) < limit {
		var line []byte
		if i := bytes.IndexByte(data, '\n'); i >= 0 {
			line, data = data[:i], data[i+1:]
		} else {
			line, data = data, nil
		}

		// rg --no-heading --line-number output: PATH:LINENUM:JSONCONTENT
		// Split on the first two colons only.
		filePath, rest, ok := strings.Cut(string(line), ":")
		if !ok {
			continue
		}
		_, jsonContent, ok := strings.Cut(rest, ":")
		if !ok {
			continue
		}

		var record map[string]any
		if err := json.Unmarshal([]byte(jsonContent), &record); err != nil {
			continue
		}

		m, ok := recordToMatch(record, filePath, source, terms)
		if !ok {
			continue
		}
		if sessionHits[m.SessionID] >= 2 {
			continue
		}
		sessionHits[m.SessionID]++
		matches = append(matches, m)
	}

	return matches, nil
}

// deepFallback walks roots recursively and scans each .jsonl file line by line.
func deepFallback(terms []string, roots []string, source string, limit int) ([]Match, error) {
	sessionHits := make(map[string]int)
	var matches []Match

	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil // skip unreadable entries
			}
			if d.IsDir() && d.Name() == "subagents" {
				return filepath.SkipDir
			}
			if d.IsDir() || filepath.Ext(path) != ".jsonl" {
				return nil
			}

			f, err := os.Open(path)
			if err != nil {
				return nil
			}
			defer f.Close()

			sc := bufio.NewScanner(f)
			sc.Buffer(make([]byte, 1024*1024), 10*1024*1024)
			for sc.Scan() {
				if len(matches) >= limit {
					return filepath.SkipAll
				}
				var record map[string]any
				if err := json.Unmarshal(sc.Bytes(), &record); err != nil {
					continue
				}
				m, ok := recordToMatch(record, path, source, terms)
				if !ok {
					continue
				}
				if sessionHits[m.SessionID] >= 2 {
					continue
				}
				sessionHits[m.SessionID]++
				matches = append(matches, m)
			}
			return sc.Err()
		})
		if err != nil {
			return matches, err
		}
		if len(matches) >= limit {
			break
		}
	}
	return matches, nil
}

// recordToMatch parses a JSONL record into a Match, applying source-specific
// field extraction and AND term re-verification. Returns ok=false to skip.
func recordToMatch(record map[string]any, filePath, source string, terms []string) (Match, bool) {
	var role, sessionID string
	var ts time.Time
	var text string

	stem := fileStem(filePath)

	switch source {
	case "claude":
		recType, _ := record["type"].(string)
		if recType != "user" && recType != "assistant" {
			return Match{}, false
		}
		role = recType
		sessionID, _ = record["sessionId"].(string)
		if sessionID == "" {
			sessionID = stem
		}
		if rawTS, ok := record["timestamp"].(string); ok && rawTS != "" {
			ts, _ = time.Parse(time.RFC3339, rawTS)
		}
		text = extract.MessageText(record)

	case "cursor":
		role, _ = record["role"].(string)
		if role != "user" && role != "assistant" {
			return Match{}, false
		}
		sessionID = stem
		text = extract.StripUserQuery(extract.MessageText(record))

	default:
		return Match{}, false
	}

	lower := strings.ToLower(text)
	// Re-verify ALL terms are present (rg only matched the first term).
	for _, t := range terms {
		if !strings.Contains(lower, t) {
			return Match{}, false
		}
	}

	return Match{
		Source:    source,
		SessionID: sessionID,
		FilePath:  filePath,
		Role:      role,
		Snippet:   buildSnippet(text, terms[0]),
		Timestamp: ts,
	}, true
}

// buildSnippet builds a ~80-char context window around the first occurrence of
// term in text. Rune-safe; total snippet is capped at ~200 runes. Internal
// whitespace (including newlines) is collapsed to single spaces.
func buildSnippet(text, term string) string {
	normalized := collapseWhitespace(text)
	lower := strings.ToLower(normalized)
	termLower := strings.ToLower(term)

	idx := strings.Index(lower, termLower)
	if idx < 0 {
		// Term not found after normalization; return a truncated head.
		return truncateRunes(normalized, 200)
	}

	const window = 80
	runes := []rune(normalized)

	// Convert byte offset to rune offset for safe slicing.
	runeIdx := utf8.RuneCountInString(normalized[:idx])
	termRuneLen := utf8.RuneCountInString(term)

	start := runeIdx - window
	if start < 0 {
		start = 0
	}
	end := runeIdx + termRuneLen + window
	if end > len(runes) {
		end = len(runes)
	}

	prefix, suffix := "", ""
	if start > 0 {
		prefix = "..."
	}
	if end < len(runes) {
		suffix = "..."
	}

	snippet := prefix + string(runes[start:end]) + suffix
	return truncateRunes(snippet, 200)
}

// collapseWhitespace replaces runs of whitespace (including newlines) with a
// single space and trims leading/trailing whitespace.
func collapseWhitespace(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	prevSpace := false
	for _, r := range s {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			if !prevSpace {
				b.WriteRune(' ')
			}
			prevSpace = true
		} else {
			b.WriteRune(r)
			prevSpace = false
		}
	}
	return strings.TrimSpace(b.String())
}

// truncateRunes truncates s to at most max runes (rune-safe).
func truncateRunes(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max])
}

// fileStem returns the base name of path without its extension.
func fileStem(path string) string {
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}
