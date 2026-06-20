// Package model defines the shared types used across CC-Search.
package model

import "time"

// Source identifies where a session came from.
const (
	SourceClaude = "claude"
	SourceCursor = "cursor"
)

// Session is the unified representation of a single chat session,
// regardless of whether it originated from Claude Code or Cursor.
type Session struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	Source       string    `json:"source"`
	ProjectPath  string    `json:"project_path"`
	UpdatedAt    time.Time `json:"updated_at"`
	MessageCount int       `json:"message_count,omitempty"`
	// FilePath is the absolute path to the session's .jsonl file.
	FilePath string `json:"file_path,omitempty"`
	// FirstPrompt is the first user message, used for search and previews.
	FirstPrompt string `json:"first_prompt,omitempty"`
	// ResumeCmd is a copy-pasteable command to resume the session.
	// Empty for sources that have no CLI resume (e.g. Cursor).
	ResumeCmd string `json:"resume_cmd,omitempty"`
}
