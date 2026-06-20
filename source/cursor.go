package source

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"cc-search/extract"
	"cc-search/model"
)

// ListCursor walks ~/.cursor/projects and returns one Session per *.jsonl file
// found under an agent-transcripts directory.
func ListCursor() ([]model.Session, error) {
	baseDir := extract.HomeSubdir(".cursor", "projects")
	if _, err := os.Stat(baseDir); err != nil {
		return nil, nil
	}

	var sessions []model.Session
	var firstErr error

	err := filepath.WalkDir(baseDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			// Skip nested subagent transcripts; they are not top-level chats.
			if d.Name() == "subagents" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".jsonl") {
			return nil
		}
		// Only process files that live inside an agent-transcripts subtree.
		if !containsSegment(path, "agent-transcripts") {
			return nil
		}

		sess, parseErr := parseCursorFile(path)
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

// containsSegment reports whether any path element equals seg.
func containsSegment(path, seg string) bool {
	parts := strings.Split(filepath.ToSlash(path), "/")
	for _, p := range parts {
		if p == seg {
			return true
		}
	}
	return false
}

// parseCursorFile reads a single Cursor agent-transcript .jsonl file.
func parseCursorFile(path string) (model.Session, error) {
	f, err := os.Open(path)
	if err != nil {
		return model.Session{}, err
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 10*1024*1024)

	var (
		firstPrompt  string
		messageCount int
	)

	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var rec map[string]any
		if err := json.Unmarshal(line, &rec); err != nil {
			continue
		}

		role, _ := rec["role"].(string)
		if role != "user" && role != "assistant" {
			continue
		}
		messageCount++

		if role == "user" && firstPrompt == "" {
			firstPrompt = extract.StripUserQuery(extract.MessageText(rec))
		}
	}
	if sc.Err() != nil {
		return model.Session{}, sc.Err()
	}

	sessionID := strings.TrimSuffix(filepath.Base(path), ".jsonl")

	// Derive project path from the path segment immediately before agent-transcripts.
	// Layout: .../<encoded-project>/agent-transcripts/<uuid>/<uuid>.jsonl
	projectPath := projectPathFromCursorPath(path)

	// UpdatedAt from file mtime (Cursor JSONL has no per-message timestamps).
	var updatedAt time.Time
	if fi, err := os.Stat(path); err == nil {
		updatedAt = fi.ModTime()
	}

	title := extract.Truncate(firstPrompt, 80)
	if title == "" {
		title = sessionID
	}

	return model.Session{
		ID:           sessionID,
		Title:        title,
		Source:       model.SourceCursor,
		ProjectPath:  projectPath,
		UpdatedAt:    updatedAt,
		MessageCount: messageCount,
		FilePath:     path,
		FirstPrompt:  extract.Truncate(firstPrompt, 200),
		// ResumeCmd intentionally empty — Cursor has no CLI resume.
	}, nil
}

// projectPathFromCursorPath extracts and decodes the <encoded-project> segment,
// which is the path element immediately before "agent-transcripts".
func projectPathFromCursorPath(path string) string {
	parts := strings.Split(filepath.ToSlash(path), "/")
	for i, p := range parts {
		if p == "agent-transcripts" && i > 0 {
			return extract.DecodeProjectFolder(parts[i-1])
		}
	}
	return ""
}
