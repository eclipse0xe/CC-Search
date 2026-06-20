// Package extract provides helpers for pulling human-readable data out of
// the JSONL session files written by Claude Code and Cursor.
package extract

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

var userQueryRe = regexp.MustCompile(`(?s)<user_query>\s*(.*?)\s*</user_query>`)

// TextFromContent extracts plain text from a message "content" value.
//
// The value may be:
//   - a plain string
//   - an array of blocks like {"type":"text","text":"..."} or
//     {"type":"tool_result","content":...}
//
// Anything else is ignored. Blocks are joined with single spaces.
func TextFromContent(content any) string {
	switch v := content.(type) {
	case string:
		return v
	case []any:
		var parts []string
		for _, item := range v {
			block, ok := item.(map[string]any)
			if !ok {
				continue
			}
			blockType, _ := block["type"].(string)
			switch blockType {
			case "text":
				if t, ok := block["text"].(string); ok && t != "" {
					parts = append(parts, t)
				}
			case "tool_result":
				if t, ok := block["content"].(string); ok && t != "" {
					parts = append(parts, t)
				}
			}
		}
		return strings.Join(parts, " ")
	default:
		return ""
	}
}

// MessageText extracts text from a record's "message" object, handling the
// shape used by both Claude Code and Cursor:
//
//	{"message": {"content": <string|array>}}
func MessageText(record map[string]any) string {
	message, ok := record["message"].(map[string]any)
	if !ok {
		return ""
	}
	return TextFromContent(message["content"])
}

// StripUserQuery removes the <user_query>...</user_query> wrapper that Cursor
// adds around the user's prompt, returning the inner text. If no wrapper is
// present the input is returned unchanged (trimmed).
func StripUserQuery(s string) string {
	if m := userQueryRe.FindStringSubmatch(s); m != nil {
		return strings.TrimSpace(m[1])
	}
	return strings.TrimSpace(s)
}

// Truncate shortens s to at most max runes, appending no ellipsis.
// It is rune-safe so multi-byte characters are never split.
func Truncate(s string, max int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max])
}

// DecodeProjectFolder converts an encoded project-folder name back into a
// filesystem path.
//
// Claude Code and Cursor name project folders by replacing every
// non-alphanumeric character in the original path with '-', e.g.
// "/Users/you/My_Proj/foo" becomes "-Users-you-My-Proj-foo". That encoding is
// lossy (both '/' and '_' map to '-'), so it cannot be reversed by string
// manipulation alone. We first try to reconstruct the real path by walking the
// filesystem (resolveEncodedPath); if that fails we fall back to a naive
// dash->slash replacement, which is only approximate.
func DecodeProjectFolder(folder string) string {
	if folder == "" {
		return ""
	}
	if resolved := resolveEncodedPath(folder); resolved != "" {
		return resolved
	}
	decoded := strings.ReplaceAll(folder, "-", "/")
	if !strings.HasPrefix(decoded, "/") {
		decoded = "/" + decoded
	}
	return decoded
}

var (
	resolveCacheMu sync.Mutex
	resolveCache   = map[string]string{}
)

// normalizeName applies the same encoding Claude/Cursor use: every
// non-alphanumeric character becomes '-'.
func normalizeName(name string) string {
	var b strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteRune('-')
		}
	}
	return b.String()
}

// resolveEncodedPath reconstructs the real absolute path for an encoded folder
// name by walking the filesystem from "/", greedily matching each existing
// directory whose normalized name accounts for one or more encoded tokens.
// Returns "" if the path cannot be fully resolved on disk. Results are cached.
func resolveEncodedPath(folder string) string {
	resolveCacheMu.Lock()
	if hit, ok := resolveCache[folder]; ok {
		resolveCacheMu.Unlock()
		return hit
	}
	resolveCacheMu.Unlock()

	// A leading dash represents the leading slash of an absolute path.
	tokens := strings.Split(strings.TrimPrefix(folder, "-"), "-")
	cur := "/"
	i := 0
	for i < len(tokens) {
		entries, err := os.ReadDir(cur)
		if err != nil {
			return ""
		}
		bestLen := 0
		bestName := ""
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			nameTokens := strings.Split(normalizeName(e.Name()), "-")
			k := len(nameTokens)
			// Prefer the longest match so names containing separators
			// (e.g. "MY_BIN" -> two tokens) win over shorter coincidences.
			if k > bestLen && i+k <= len(tokens) && slicesEqual(tokens[i:i+k], nameTokens) {
				bestLen = k
				bestName = e.Name()
			}
		}
		if bestLen == 0 {
			return ""
		}
		cur = filepath.Join(cur, bestName)
		i += bestLen
	}

	resolveCacheMu.Lock()
	resolveCache[folder] = cur
	resolveCacheMu.Unlock()
	return cur
}

func slicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// FormatProjectPath replaces the user's home directory prefix with "~".
func FormatProjectPath(path string) string {
	if path == "" {
		return ""
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	if rest, ok := strings.CutPrefix(path, home); ok {
		return "~" + rest
	}
	return path
}

// HomeSubdir returns an absolute path under the user's home directory,
// joining the provided path elements. It returns an empty string if the
// home directory cannot be determined.
func HomeSubdir(elem ...string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(append([]string{home}, elem...)...)
}
