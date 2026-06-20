// Package source discovers and parses Claude Code and Cursor session files,
// returning unified model.Session slices.
package source

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"cc-search/extract"
	"cc-search/model"
)

// ListClaude walks ~/.claude/projects and returns one Session per *.jsonl file.
// Directories named "subagents" (at any depth) are skipped entirely.
// A single corrupt line never aborts the whole file; a corrupt file is silently skipped.
func ListClaude() ([]model.Session, error) {
	baseDir := extract.HomeSubdir(".claude", "projects")
	if _, err := os.Stat(baseDir); err != nil {
		return nil, nil
	}

	var sessions []model.Session
	var firstErr error

	err := filepath.WalkDir(baseDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil // skip unreadable entries
		}
		// Skip any subtree rooted at a "subagents" directory.
		if d.IsDir() && d.Name() == "subagents" {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".jsonl") {
			return nil
		}

		sess, parseErr := parseClaudeFile(path)
		if parseErr != nil {
			if firstErr == nil {
				firstErr = parseErr
			}
			return nil
		}
		sessions = append(sessions, sess)
		return nil
	})
	if err != nil && firstErr == nil {
		firstErr = err
	}

	sort.Slice(sessions, func(i, j int) bool {
		return sessions[i].UpdatedAt.After(sessions[j].UpdatedAt)
	})

	if len(sessions) > 0 {
		return sessions, nil
	}
	return sessions, firstErr
}

// parseClaudeFile reads a single Claude Code .jsonl file and constructs a Session.
func parseClaudeFile(path string) (model.Session, error) {
	f, err := os.Open(path)
	if err != nil {
		return model.Session{}, err
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 10*1024*1024)

	var (
		sessionID     string
		customTitle   string
		aiTitle       string
		firstPrompt   string
		lastTimestamp time.Time
		cwd           string
		messageCount  int
	)

	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var rec map[string]any
		if err := json.Unmarshal(line, &rec); err != nil {
			continue // skip malformed lines
		}

		recType, _ := rec["type"].(string)
		sid, _ := rec["sessionId"].(string)
		if sid != "" && sessionID == "" {
			sessionID = sid
		}

		switch recType {
		case "custom-title":
			if t, ok := rec["customTitle"].(string); ok && t != "" {
				customTitle = t // keep the LAST one seen
			}
		case "ai-title":
			if t, ok := rec["aiTitle"].(string); ok && t != "" {
				aiTitle = t
			}
		case "summary":
			// Only use summary as aiTitle fallback if no ai-title seen yet.
			if aiTitle == "" {
				if t, ok := rec["summary"].(string); ok && t != "" {
					aiTitle = t
				}
			}
		case "user", "assistant":
			messageCount++

			// Capture cwd from the first non-empty occurrence.
			if cwd == "" {
				if c, ok := rec["cwd"].(string); ok && c != "" {
					cwd = c
				}
			}

			// Track the latest timestamp.
			if ts, ok := rec["timestamp"].(string); ok && ts != "" {
				if t, err := time.Parse(time.RFC3339, ts); err == nil {
					if t.After(lastTimestamp) {
						lastTimestamp = t
					}
				}
			}

			// First user prompt (only capture once).
			if recType == "user" && firstPrompt == "" {
				firstPrompt = extract.MessageText(rec)
			}
		}
	}
	if sc.Err() != nil {
		return model.Session{}, sc.Err()
	}

	// Fallback session ID to file name without extension.
	fileName := filepath.Base(path)
	if sessionID == "" {
		sessionID = strings.TrimSuffix(fileName, ".jsonl")
	}

	// Project path: prefer cwd captured from records; fall back to decoding the
	// parent directory name (the <encoded-project> segment).
	projectPath := cwd
	if projectPath == "" {
		projectPath = extract.DecodeProjectFolder(filepath.Base(filepath.Dir(path)))
	}

	// UpdatedAt: prefer the latest timestamp from records; fall back to mtime.
	updatedAt := lastTimestamp
	if updatedAt.IsZero() {
		if fi, err := os.Stat(path); err == nil {
			updatedAt = fi.ModTime()
		}
	}

	// Title priority: customTitle > aiTitle/summary > truncated first prompt > session ID.
	title := customTitle
	if title == "" {
		title = aiTitle
	}
	if title == "" && firstPrompt != "" {
		title = extract.Truncate(firstPrompt, 80)
	}
	if title == "" {
		title = sessionID
	}

	// ResumeCmd is only useful when we have a real project path.
	resumeCmd := ""
	if projectPath != "" && projectPath != "unknown" {
		resumeCmd = fmt.Sprintf("cd %s && claude -r %s", projectPath, sessionID)
	}

	return model.Session{
		ID:           sessionID,
		Title:        title,
		Source:       model.SourceClaude,
		ProjectPath:  projectPath,
		UpdatedAt:    updatedAt,
		MessageCount: messageCount,
		FilePath:     path,
		FirstPrompt:  extract.Truncate(firstPrompt, 200),
		ResumeCmd:    resumeCmd,
	}, nil
}
