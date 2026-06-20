# CC-Search

<p align="center">
  <img src="assets/cc-search-header.png" alt="CC-Search - find your past AI coding chats, fast" width="800">
</p>

A little command-line tool I built to find my old cluttered AI chats again.

## The problem this solves

I bounce between **Claude Code** and **Cursor** all day, and both of them quietly save every conversation to disk. The trouble is, once a chat scrolls out of view it's basically gone. A week later I'm trying to remember *"where was that session where I figured out the Bedrock token-cost thing?"* and there's no good way to look it up. The history is sitting right there in `~/.claude` and `~/.cursor`, but it's a pile of `.jsonl` files with UUID names — not exactly browsable.

So I wrote CC-Search. It reads those files directly and gives me two things I kept wishing for:

- **`list`** — a single, recency-sorted view of *all* my recent chats across every project, with real titles (not UUIDs). Think of it like the "recent chats" sidebar in the Claude app, except it spans both tools and every working directory.
- **`search`** — find a past conversation by title, or dig into the full message content when I only remember a phrase someone said.

It's fast, it runs entirely on your machine, and it has zero external dependencies.

## A quick look

```
$ cc-search list --days 7 --limit 3

RECENT SESSIONS (3 shown)
============================================================
[1] Add JWT refresh-token rotation
    Source:   claude
    Project:  ~/code/acme-api
    Updated:  2026-06-19 15:21
    Messages: 42
    Session:  3f8a1c20-1b2d-4e7a-9c11-0a1b2c3d4e5f
    Resume:   cd ~/code/acme-api && claude -r 3f8a1c20-...

[2] Debug flaky Postgres connection pool
    Source:   cursor
    Project:  ~/code/acme-api
    Updated:  2026-06-18 09:47
    Messages: 18
    Session:  7d4e9b13-aa01-42c8-8f3e-2b6c5d8e1a90
    File:     ~/.cursor/projects/.../7d4e9b13-....jsonl

[3] Set up GitHub Actions CI pipeline
    Source:   claude
    Project:  ~/code/web-dashboard
    Updated:  2026-06-17 21:05
    Messages: 27
    Session:  b1029384-cc55-4d66-a778-99aabbccddee
    Resume:   cd ~/code/web-dashboard && claude -r b1029384-...
```

For Claude Code sessions you get a copy-paste `Resume:` line, so you can jump straight back into the conversation. (Cursor doesn't have a CLI resume, so those entries show the transcript file path instead.)

## Installing

You'll need Go 1.21 or newer. That's the only requirement.

```sh
# clone it
git clone https://github.com/eclipse0xe/CC-Search.git
cd CC-Search

# build a local binary
go build -o cc-search .

# ...or install it onto your PATH
go install .   # lands in $(go env GOPATH)/bin
```

Optional but nice to have: [ripgrep](https://github.com/BurntSushi/ripgrep) (`rg`). If it's installed, deep search is noticeably faster. If it isn't, CC-Search falls back to its own pure-Go scanner — same results, just a bit slower on big histories.

## Using it

```
cc-search list   [flags]
cc-search search [flags] <query>
```

### Examples

```sh
# everything recent, newest first (defaults to 30)
cc-search list

# show way more than the default
cc-search list --limit 0          # 0 means "no limit"

# just the last week
cc-search list --days 7

# only my Cursor chats
cc-search list --source cursor

# only Claude chats (cc is a handy alias for claude)
cc-search list --source=cc

# narrow to one project
cc-search list --project myapp

# find a chat by its title / opening prompt
cc-search search "kubernetes rbac"

# can't remember the title? search the actual message content
cc-search search --deep "docker compose"

# combine filters: Claude chats about auth from the last month
cc-search search "auth" --source=cc --days 30

# pipe it somewhere — JSON output for scripts and agents
cc-search list --json
```

The search query can go before or after the flags, whichever feels natural.

### Flags

Both commands share the same set of filters:

| Flag | Default | What it does |
|------|---------|--------------|
| `--source` | `all` | Which tool to look at: `cc`/`claude`, `cu`/`cursor`, or `all` (case-insensitive) |
| `--limit` | `30` (list) / `20` (search) | Max results to show. Use `0` for no limit |
| `--days` | `0` | Only chats updated in the last N days (`0` = no limit) |
| `--project` | _(none)_ | Keep only chats whose project path contains this text |
| `--json` | `false` | Print JSON instead of the pretty text view |

And `search` adds one more:

| Flag | Default | What it does |
|------|---------|--------------|
| `--deep` | `false` | Search full message content instead of just titles (slower; uses ripgrep if available) |

## Where it looks

| Tool | Location |
|------|----------|
| Claude Code | `~/.claude/projects/**/*.jsonl` |
| Cursor | `~/.cursor/projects/**/agent-transcripts/**/*.jsonl` |

It reads these files directly, so there's nothing to index ahead of time and no database to keep in sync. Sub-agent transcripts (anything under a `subagents/` folder) are skipped, since those aren't really top-level chats.

## How it comes up with titles

Claude Code stores a few different "title" hints inside each session file, so CC-Search picks the best one it can find, in this order:

1. A custom title you set yourself
2. The auto-generated AI title (or an older summary)
3. The first thing you typed, trimmed down
4. Worst case, the session's UUID

Cursor doesn't record a title at all, so it just uses your first message (with Cursor's `<user_query>` wrapper stripped off), and falls back to the UUID if the chat was empty.

## Good to know

- **It never leaves your machine.** CC-Search only reads local files and prints to your terminal. No network calls, no telemetry.
- **Deep search treats your query literally**, not as a regex, so punctuation and symbols won't surprise you. When you give it multiple words, all of them have to appear (AND matching).
- **Project paths are reconstructed, not stored.** Both tools encode the project folder by mashing special characters into dashes, which isn't perfectly reversible. CC-Search matches the encoded name back against your actual folders to recover the real path; if the folder has since moved or been deleted, it falls back to a best-guess decode.
- **Deep search shows at most two hits per session**, so one chatty session can't crowd out everything else.

## Contributing

This started as a personal scratch-my-own-itch tool, but if it's useful to you, issues and PRs are welcome. It's deliberately small and dependency-free — please keep it that way where you can.

## License

MIT — do whatever you'd like with it. See [LICENSE](LICENSE) for the full text.
