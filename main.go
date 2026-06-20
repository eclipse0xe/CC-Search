// CC-Search lists and searches your Claude Code and Cursor chat history.
package main

import (
	"fmt"
	"os"

	"cc-search/cmd"
)

const usage = `CC-Search - list and search Claude Code & Cursor chat history

Usage:
  cc-search list   [flags]            List recent chats across all projects
  cc-search search [flags] <query>    Search chats by title/content

List flags:
  --source cc|claude|cursor|all   Source to list (default: all); cc=claude, cu=cursor
  --limit N                       Max results (default: 30)
  --project SUBSTR                Filter by project path substring
  --days N                        Only show chats updated in the last N days (0 = no limit)
  --json                          Output JSON

Search flags:
  --deep                          Search full message content (needs ripgrep for speed)
  --source cc|claude|cursor|all   Source to search (default: all); cc=claude, cu=cursor
  --limit N                       Max results (default: 20)
  --project SUBSTR                Filter by project path substring
  --days N                        Only show chats updated in the last N days (0 = no limit)
  --json                          Output JSON

Examples:
  cc-search list
  cc-search list --source cursor --limit 10
  cc-search list --days 7
  cc-search search "kubernetes rbac"
  cc-search search --deep "docker compose" --source claude
  cc-search search "auth" --source=cc --days 30
`

func main() {
	if len(os.Args) < 2 {
		fmt.Print(usage)
		os.Exit(1)
	}

	var err error
	switch os.Args[1] {
	case "list":
		err = cmd.RunList(os.Args[2:])
	case "search":
		err = cmd.RunSearch(os.Args[2:])
	case "-h", "--help", "help":
		fmt.Print(usage)
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", os.Args[1])
		fmt.Print(usage)
		os.Exit(1)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
