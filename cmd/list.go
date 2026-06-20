// Package cmd implements the CC-Search subcommands.
package cmd

import (
	"flag"
	"fmt"
	"sort"
	"strings"
	"time"

	"cc-search/model"
	"cc-search/output"
	"cc-search/source"
)

// normalizeSource maps user-provided source aliases to a canonical value:
// "cc"/"claude" -> model.SourceClaude, "cursor"/"cu" -> model.SourceCursor,
// "all"/"" -> "all". Returns ok=false for anything else.
func normalizeSource(s string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "cc", "claude":
		return model.SourceClaude, true
	case "cursor", "cu":
		return model.SourceCursor, true
	case "all", "":
		return "all", true
	default:
		return "", false
	}
}

// filterByDays keeps sessions whose UpdatedAt is within the last `days` days.
// days <= 0 returns the input unchanged. Sessions with a zero UpdatedAt are
// dropped when a day filter is active.
func filterByDays(sessions []model.Session, days int) []model.Session {
	if days <= 0 {
		return sessions
	}
	cutoff := time.Now().AddDate(0, 0, -days)
	var out []model.Session
	for _, s := range sessions {
		if s.UpdatedAt.IsZero() || s.UpdatedAt.Before(cutoff) {
			continue
		}
		out = append(out, s)
	}
	return out
}

// collectSessions gathers sessions from the requested source ("claude",
// "cursor", or "all"). Errors from an individual source are ignored as long as
// the other source returns data; a partial listing is better than none.
func collectSessions(src string) []model.Session {
	var sessions []model.Session
	if src == model.SourceClaude || src == "all" {
		if s, err := source.ListClaude(); err == nil {
			sessions = append(sessions, s...)
		}
	}
	if src == model.SourceCursor || src == "all" {
		if s, err := source.ListCursor(); err == nil {
			sessions = append(sessions, s...)
		}
	}
	return sessions
}

// sortByRecency orders sessions newest-first.
func sortByRecency(sessions []model.Session) {
	sort.SliceStable(sessions, func(i, j int) bool {
		return sessions[i].UpdatedAt.After(sessions[j].UpdatedAt)
	})
}

// filterByProject keeps sessions whose project path contains the substring
// (case-insensitive). An empty filter keeps everything.
func filterByProject(sessions []model.Session, filter string) []model.Session {
	if filter == "" {
		return sessions
	}
	f := strings.ToLower(filter)
	var out []model.Session
	for _, s := range sessions {
		if strings.Contains(strings.ToLower(s.ProjectPath), f) {
			out = append(out, s)
		}
	}
	return out
}

// parseFlags parses flags that may be interspersed with positional arguments.
// Go's flag package stops at the first non-flag token, so we parse in a loop,
// peeling off one positional at a time and re-parsing the remainder. Returns
// the collected positional arguments.
func parseFlags(fs *flag.FlagSet, args []string) ([]string, error) {
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		rem := fs.Args()
		if len(rem) == 0 {
			return positional, nil
		}
		positional = append(positional, rem[0])
		args = rem[1:]
	}
}

// RunList implements `cc-search list`.
func RunList(args []string) error {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	src := fs.String("source", "all", "which source to list: cc|claude|cursor|cu|all")
	limit := fs.Int("limit", 30, "maximum number of sessions to show")
	project := fs.String("project", "", "filter to sessions whose project path contains this substring")
	days := fs.Int("days", 0, "only show chats updated in the last N days (0 = no limit)")
	jsonOut := fs.Bool("json", false, "output JSON instead of text")
	if _, err := parseFlags(fs, args); err != nil {
		return err
	}

	normalized, ok := normalizeSource(*src)
	if !ok {
		return fmt.Errorf("invalid --source %q (use cc|claude|cursor|all)", *src)
	}

	sessions := collectSessions(normalized)
	sessions = filterByProject(sessions, *project)
	sessions = filterByDays(sessions, *days)
	sortByRecency(sessions)
	if *limit > 0 && len(sessions) > *limit {
		sessions = sessions[:*limit]
	}

	return output.PrintSessions(sessions, "", *jsonOut)
}
