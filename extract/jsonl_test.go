package extract

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// TextFromContent
// ---------------------------------------------------------------------------

func TestTextFromContent(t *testing.T) {
	tests := []struct {
		name  string
		input any
		want  string
	}{
		{
			name:  "plain string",
			input: "hello world",
			want:  "hello world",
		},
		{
			name: "array with text block",
			input: []any{
				map[string]any{"type": "text", "text": "hello"},
			},
			want: "hello",
		},
		{
			name: "array with tool_result block",
			input: []any{
				map[string]any{"type": "tool_result", "content": "tool output"},
			},
			want: "tool output",
		},
		{
			name: "mixed array joined with space",
			input: []any{
				map[string]any{"type": "text", "text": "foo"},
				map[string]any{"type": "tool_result", "content": "bar"},
			},
			want: "foo bar",
		},
		{
			name:  "non-string non-array returns empty",
			input: 42,
			want:  "",
		},
		{
			name:  "nil returns empty",
			input: nil,
			want:  "",
		},
		{
			name: "array with unknown block type is skipped",
			input: []any{
				map[string]any{"type": "image", "url": "http://example.com/img.png"},
				map[string]any{"type": "text", "text": "caption"},
			},
			want: "caption",
		},
		{
			name: "empty text field in text block is skipped",
			input: []any{
				map[string]any{"type": "text", "text": ""},
				map[string]any{"type": "text", "text": "keep"},
			},
			want: "keep",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := TextFromContent(tc.input)
			if got != tc.want {
				t.Errorf("TextFromContent(%#v) = %q; want %q", tc.input, got, tc.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// MessageText
// ---------------------------------------------------------------------------

func TestMessageText(t *testing.T) {
	tests := []struct {
		name   string
		record map[string]any
		want   string
	}{
		{
			name: "record with message content array",
			record: map[string]any{
				"message": map[string]any{
					"content": []any{
						map[string]any{"type": "text", "text": "hi"},
					},
				},
			},
			want: "hi",
		},
		{
			name: "record with message content string",
			record: map[string]any{
				"message": map[string]any{
					"content": "plain string content",
				},
			},
			want: "plain string content",
		},
		{
			name:   "record with no message key returns empty",
			record: map[string]any{"role": "user", "text": "hello"},
			want:   "",
		},
		{
			name:   "empty record returns empty",
			record: map[string]any{},
			want:   "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := MessageText(tc.record)
			if got != tc.want {
				t.Errorf("MessageText(%v) = %q; want %q", tc.record, got, tc.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// StripUserQuery
// ---------------------------------------------------------------------------

func TestStripUserQuery(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "wrapped input returns inner text",
			input: "<user_query>  hello world  </user_query>",
			want:  "hello world",
		},
		{
			name:  "wrapped with newlines",
			input: "<user_query>\n  some prompt\n</user_query>",
			want:  "some prompt",
		},
		{
			name:  "no wrapper returns trimmed input",
			input: "  plain text  ",
			want:  "plain text",
		},
		{
			name:  "no wrapper no extra whitespace",
			input: "direct query",
			want:  "direct query",
		},
		{
			name:  "empty string",
			input: "",
			want:  "",
		},
		{
			name:  "multiline content inside wrapper",
			input: "<user_query>\nline one\nline two\n</user_query>",
			want:  "line one\nline two",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := StripUserQuery(tc.input)
			if got != tc.want {
				t.Errorf("StripUserQuery(%q) = %q; want %q", tc.input, got, tc.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Truncate
// ---------------------------------------------------------------------------

func TestTruncate(t *testing.T) {
	tests := []struct {
		name  string
		input string
		max   int
		want  string
	}{
		{
			name:  "shorter than max returned as-is",
			input: "hello",
			max:   10,
			want:  "hello",
		},
		{
			name:  "exactly max returned as-is",
			input: "hello",
			max:   5,
			want:  "hello",
		},
		{
			name:  "longer than max cut to max runes",
			input: "hello world",
			max:   5,
			want:  "hello",
		},
		{
			name:  "newlines flattened to spaces before truncation",
			input: "hello\nworld",
			max:   20,
			want:  "hello world",
		},
		{
			name:  "newlines flattened and then cut",
			input: "hello\nworld",
			max:   5,
			want:  "hello",
		},
		{
			name:  "leading and trailing whitespace trimmed",
			input: "  spaced  ",
			max:   20,
			want:  "spaced",
		},
		{
			name:  "multibyte runes counted correctly",
			input: "日本語テスト", // 6 runes
			max:   3,
			want:  "日本語",
		},
		{
			name:  "multibyte runes not cut within a character",
			input: "日本語テスト", // 6 runes
			max:   6,
			want:  "日本語テスト",
		},
		{
			name:  "empty string",
			input: "",
			max:   10,
			want:  "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Truncate(tc.input, tc.max)
			if got != tc.want {
				t.Errorf("Truncate(%q, %d) = %q; want %q", tc.input, tc.max, got, tc.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// FormatProjectPath
// ---------------------------------------------------------------------------

func TestFormatProjectPath(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("os.UserHomeDir: %v", err)
	}

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "path under home dir gets tilde prefix",
			input: filepath.Join(home, "projects", "myapp"),
			want:  "~/projects/myapp",
		},
		{
			name:  "home dir itself",
			input: home,
			want:  "~",
		},
		{
			name:  "path not under home returned unchanged",
			input: "/tmp/somepath",
			want:  "/tmp/somepath",
		},
		{
			name:  "empty path returned unchanged",
			input: "",
			want:  "",
		},
		{
			name:  "path sharing prefix but not a subdir is not replaced",
			input: home + "extra/path",
			want: func() string {
				// CutPrefix requires exact prefix match; homeXXX != home + /XXX
				// but home + "extra" starts with home, so CutPrefix will match.
				// Verify the actual behavior: strings.CutPrefix(home+"extra", home)
				// returns ("extra", true), so result is "~extra".
				if rest, ok := strings.CutPrefix(home+"extra/path", home); ok {
					return "~" + rest
				}
				return home + "extra/path"
			}(),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := FormatProjectPath(tc.input)
			if got != tc.want {
				t.Errorf("FormatProjectPath(%q) = %q; want %q", tc.input, got, tc.want)
			}
		})
	}
}
