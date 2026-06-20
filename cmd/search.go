package cmd

import (
	"flag"
	"fmt"
	"sort"
	"strings"
	"time"

	"cc-search/extract"
	"cc-search/model"
	"cc-search/output"
	"cc-search/search"
)

// matchesAllTerms reports whether text contains every term (case-insensitive).
func matchesAllTerms(text string, terms []string) bool {
	lower := strings.ToLower(text)
	for _, t := range terms {
		if !strings.Contains(lower, t) {
			return false
		}
	}
	return true
}

// metadataSearch filters the session listing by title + first prompt.
func metadataSearch(sessions []model.Session, terms []string) []model.Session {
	var out []model.Session
	for _, s := range sessions {
		if matchesAllTerms(s.Title+" "+s.FirstPrompt, terms) {
			out = append(out, s)
		}
	}
	return out
}

// rootsForSource maps a source name to the directories its sessions live in.
func rootsForSource(src string) map[string]string {
	roots := map[string]string{}
	if src == model.SourceClaude || src == "all" {
		if d := extract.HomeSubdir(".claude", "projects"); d != "" {
			roots[model.SourceClaude] = d
		}
	}
	if src == model.SourceCursor || src == "all" {
		if d := extract.HomeSubdir(".cursor", "projects"); d != "" {
			roots[model.SourceCursor] = d
		}
	}
	return roots
}

// deepSearch runs full-text search per source and enriches each match with the
// matching session's metadata (title, project, resume command) when available.
func deepSearch(query string, src string, limit int) ([]output.SearchRow, error) {
	lookup := map[string]model.Session{}
	for _, s := range collectSessions(src) {
		lookup[s.ID] = s
	}

	var rows []output.SearchRow
	for srcName, root := range rootsForSource(src) {
		matches, err := search.Deep(query, []string{root}, srcName, limit)
		if err != nil {
			return nil, err
		}
		for _, m := range matches {
			row := output.SearchRow{Snippet: m.Snippet, Role: m.Role}
			if s, ok := lookup[m.SessionID]; ok {
				row.Session = s
			} else {
				// Fall back to the bare facts from the match itself.
				row.Session = model.Session{
					ID:       m.SessionID,
					Source:   m.Source,
					FilePath: m.FilePath,
					Title:    m.SessionID,
				}
			}
			if !m.Timestamp.IsZero() {
				row.Session.UpdatedAt = m.Timestamp
			}
			rows = append(rows, row)
		}
	}
	return rows, nil
}

// RunSearch implements `cc-search search`.
func RunSearch(args []string) error {
	fs := flag.NewFlagSet("search", flag.ContinueOnError)
	deep := fs.Bool("deep", false, "search full message content (slower)")
	src := fs.String("source", "all", "which source to search: cc|claude|cursor|cu|all")
	limit := fs.Int("limit", 20, "maximum number of results to show")
	project := fs.String("project", "", "filter to sessions whose project path contains this substring")
	days := fs.Int("days", 0, "only show chats updated in the last N days (0 = no limit)")
	jsonOut := fs.Bool("json", false, "output JSON instead of text")
	positional, err := parseFlags(fs, args)
	if err != nil {
		return err
	}

	query := strings.TrimSpace(strings.Join(positional, " "))
	if query == "" {
		return errEmptyQuery
	}

	normalized, ok := normalizeSource(*src)
	if !ok {
		return fmt.Errorf("invalid --source %q (use cc|claude|cursor|all)", *src)
	}

	if *deep {
		rows, err := deepSearch(query, normalized, *limit)
		if err != nil {
			return err
		}
		if *project != "" {
			pf := strings.ToLower(*project)
			var filtered []output.SearchRow
			for _, r := range rows {
				if strings.Contains(strings.ToLower(r.Session.ProjectPath), pf) {
					filtered = append(filtered, r)
				}
			}
			rows = filtered
		}
		if *days > 0 {
			cutoff := time.Now().AddDate(0, 0, -*days)
			var filtered []output.SearchRow
			for _, r := range rows {
				if r.Session.UpdatedAt.IsZero() || r.Session.UpdatedAt.Before(cutoff) {
					continue
				}
				filtered = append(filtered, r)
			}
			rows = filtered
		}
		// Newest matches first when timestamps are known.
		sort.SliceStable(rows, func(i, j int) bool {
			return rows[i].Session.UpdatedAt.After(rows[j].Session.UpdatedAt)
		})
		if *limit > 0 && len(rows) > *limit {
			rows = rows[:*limit]
		}
		return output.PrintSearchResults(rows, query, *jsonOut)
	}

	// Metadata search.
	sessions := collectSessions(normalized)
	sessions = filterByProject(sessions, *project)
	sessions = filterByDays(sessions, *days)
	terms := strings.Fields(strings.ToLower(query))
	sessions = metadataSearch(sessions, terms)
	sortByRecency(sessions)
	if *limit > 0 && len(sessions) > *limit {
		sessions = sessions[:*limit]
	}
	return output.PrintSessions(sessions, query, *jsonOut)
}
