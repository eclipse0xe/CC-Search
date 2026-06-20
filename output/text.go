// Package output formats and prints session data to stdout in either
// human-readable text or JSON form.
package output

import (
	"fmt"
	"os"
	"strings"

	"cc-search/extract"
	"cc-search/model"
)

// SearchRow is one row of search results (a session plus the matched snippet).
type SearchRow struct {
	Session model.Session `json:"session"`
	Snippet string        `json:"snippet"`
	Role    string        `json:"role"` // "user"/"assistant", may be empty
}

const divider = "============================================================"

// timeLayout is the display format for session timestamps.
const timeLayout = "2006-01-02 15:04"

// PrintSessions renders a recent-chats listing. If jsonOut is true it prints a
// JSON array of model.Session to stdout; otherwise a human-readable listing.
func PrintSessions(sessions []model.Session, query string, jsonOut bool) error {
	if jsonOut {
		return printSessionsJSON(sessions)
	}
	return printSessionsText(sessions, query)
}

// PrintSearchResults renders search results. If jsonOut is true it prints a
// JSON array; otherwise a human-readable listing with snippets.
func PrintSearchResults(rows []SearchRow, query string, jsonOut bool) error {
	if jsonOut {
		return printSearchResultsJSON(rows)
	}
	return printSearchResultsText(rows, query)
}

func printSessionsText(sessions []model.Session, query string) error {
	if query != "" {
		fmt.Fprintf(os.Stdout, "SEARCH: %q\n", query)
	} else {
		fmt.Fprintf(os.Stdout, "RECENT SESSIONS (%d shown)\n", len(sessions))
	}
	fmt.Fprintln(os.Stdout, divider)

	if len(sessions) == 0 {
		fmt.Fprintln(os.Stdout, "No sessions found.")
		return nil
	}

	for i, s := range sessions {
		if i > 0 {
			fmt.Fprintln(os.Stdout)
		}
		fmt.Fprintf(os.Stdout, "[%d] %s\n", i+1, s.Title)
		fmt.Fprintf(os.Stdout, "    Source:   %s\n", s.Source)
		fmt.Fprintf(os.Stdout, "    Project:  %s\n", extract.FormatProjectPath(s.ProjectPath))
		fmt.Fprintf(os.Stdout, "    Updated:  %s\n", formatTime(s))
		if s.MessageCount > 0 {
			fmt.Fprintf(os.Stdout, "    Messages: %d\n", s.MessageCount)
		}
		fmt.Fprintf(os.Stdout, "    Session:  %s\n", s.ID)
		printResumeOrFile(s)
	}
	return nil
}

func printSearchResultsText(rows []SearchRow, query string) error {
	fmt.Fprintf(os.Stdout, "SEARCH: %q\n", query)
	fmt.Fprintln(os.Stdout, divider)

	if len(rows) == 0 {
		fmt.Fprintln(os.Stdout, "No matches found.")
		return nil
	}

	for i, row := range rows {
		if i > 0 {
			fmt.Fprintln(os.Stdout)
		}
		s := row.Session
		title := rolePrefix(row.Role) + s.Title
		fmt.Fprintf(os.Stdout, "[%d] %s\n", i+1, title)

		if row.Snippet != "" {
			// Collapse all whitespace runs to single spaces for clean display.
			snippet := strings.Join(strings.Fields(row.Snippet), " ")
			fmt.Fprintf(os.Stdout, "    Snippet:  %s\n", snippet)
		}

		fmt.Fprintf(os.Stdout, "    Source:   %s\n", s.Source)
		fmt.Fprintf(os.Stdout, "    Project:  %s\n", extract.FormatProjectPath(s.ProjectPath))
		fmt.Fprintf(os.Stdout, "    Updated:  %s\n", formatTime(s))
		fmt.Fprintf(os.Stdout, "    Session:  %s\n", s.ID)
		printResumeOrFile(s)
	}
	return nil
}

// formatTime returns a formatted timestamp or "unknown" for the zero value.
func formatTime(s model.Session) string {
	if s.UpdatedAt.IsZero() {
		return "unknown"
	}
	return s.UpdatedAt.Local().Format(timeLayout)
}

// rolePrefix returns the role tag prefix for a search result title line.
func rolePrefix(role string) string {
	switch role {
	case "user":
		return "[USER] "
	case "assistant":
		return "[ASST] "
	default:
		return ""
	}
}

// printResumeOrFile prints either the resume command or the file path line.
func printResumeOrFile(s model.Session) {
	if s.ResumeCmd != "" {
		fmt.Fprintf(os.Stdout, "    Resume:   %s\n", s.ResumeCmd)
	} else if s.FilePath != "" {
		fmt.Fprintf(os.Stdout, "    File:     %s\n", extract.FormatProjectPath(s.FilePath))
	}
}
