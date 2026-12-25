# skillup

`skillup` is an interactive terminal UI for managing Agent Skills across coding agents.

The project is inspired by two tools:

- [goup](https://github.com/kianooshaz/goup) for the TUI workflow, layout, loading/review/result screens and overall project structure.
- [skl](https://github.com/alexastrum/skl) for the skill-manager behavior, agent support, canonical directories and lockfile format.

The application logic is implemented in Go using `bubbletea`, `bubbles` and `lipgloss`; it does not import `skl` as a library. The agent catalog and detection definitions in `internal/agent` are adapted from `skl` (MIT) so both tools support the same agent directories.

## Requirements

- Go 1.27 or later
- An interactive terminal
- `git` when installing or updating from git-based sources (public GitHub HTTPS sources can fall back to a ZIP download)

## Installation

```sh
go install github.com/kianooshaz/skillup/cmd/skillup@latest
```

Or build from a checkout:

```sh
go build -o skillup ./cmd/skillup
```

## Usage

Run `skillup` inside a project directory, or point it at one with `--dir`:

```text
skillup — interactive Agent Skills manager

Usage:
  skillup [flags]

Flags:
  -g, --global      Start in global scope
  --dir string      Project directory (default: current directory)
  -a, --agent ...   Filter by agent key (repeatable or comma-separated)
  --no-check        Skip the update check on startup
  --version         Show version
  -h, --help        Show help
```

`skillup` is intentionally TUI-only: all management actions live inside the interactive interface.

## Interactive controls

| Key | Action |
| --- | --- |
| `↑` / `↓`, `j` / `k` | Navigate skills |
| `Space` | Toggle selection |
| `a` / `n` | Select all visible / select none |
| `/` | Search installed skills |
| `d` | Show skill details and `SKILL.md` preview |
| `Enter` | Update selected skills |
| `x` | Remove selected skills |
| `+` | Add skills from a source |
| `f` | Find skills on skills.sh |
| `Tab` / `g` | Switch project/global scope |
| `i` | Restore skills from the scope lockfile |
| `y` | Sync skills shipped by `node_modules` / `package.json` |
| `N` | Create a new skill template (`init`) |
| `c` | Configure canonical directories |
| `u` | Fetch a skill prompt without installing (`use`) |
| `s` | Show failed update checks |
| `?` | Show keyboard shortcuts |
| `q` / `Esc` | Quit, clear a filter, or go back |
| `Ctrl+C` | Quit immediately |

## Features

- Discovers installed skills in the project (`.agents/skills`) and global (`~/.agents/skills`) scopes.
- Supports all 79 agent environments from `skl`, including detection, project/global directories, universal agents and agent-specific linking.
- Merges installed folders with `skills-lock.json` / `~/.agents/.skill-lock.json` and labels each skill as `tracked`, `modified`, `missing` or `untracked`.
- Starts immediately with a loading screen and checks for updates in the background while the UI stays responsive.
- Shows per-skill details: status, path, canonical path, source, source type, install mode, linked agents, description and `SKILL.md` content.
- Adds skills through a wizard: enter a source, optionally search all subdirectories, pick skills, pick agents, choose scope and symlink/copy mode, then confirm.
- Supports local folders, `owner/repo` shorthands, GitHub/GitLab tree URLs, generic git URLs, direct `SKILL.md` URLs, `.zip`/`.tar.gz` archives and `.well-known` discovery indexes.
- Searches skills.sh from inside the TUI and installs a result directly.
- Selects and updates skills, removes skills with confirmation, and restores missing or deleted skills from lockfiles.
- Creates new skill templates, edits canonical directory configuration, fetches a skill prompt without installing, and syncs skills from `node_modules` or a `package.json` `skills` field.
- Isolates per-skill failures and reports them on the failed-checks screen or the result screen without stopping the rest of the run.

## Lockfiles and compatibility

`skillup` reads and writes the same lockfiles as `skl`:

- Project scope: `skills-lock.json` in the project root (version 2; version 1 files are migrated on read).
- Global scope: `~/.agents/.skill-lock.json` (or `$XDG_STATE_HOME/skills/.skill-lock.json`, version 3).

Each entry records the source, source type, ref/commit when available, skill path/name, install mode and a portable SHA-256 folder hash. `skillup` uses the same hash framing and exclusions as `skl`, so skills installed by either tool are recognized by the other. Configuration is shared through `$XDG_CONFIG_HOME/skills/config.json` (`canonicalDir.project` and `canonicalDir.global`).

## How it works

1. Starts the terminal UI immediately.
2. In the background, discovers installed skills and merges lockfile metadata.
3. Fetches each recorded source once and compares the latest folder hash with the lockfile to detect updates.
4. Presents skills with updates, missing entries and local modifications first.
5. Installs skills once in the canonical directory, then symlinks or copies them into each selected agent directory.
6. Applies updates, removals and restores with per-skill results reported in the UI.

## Development

```sh
git clone https://github.com/kianooshaz/skillup.git
cd skillup
go run ./cmd/skillup --dir example --no-check
go test ./...
go vet ./...
```

A `Makefile` wraps common workflows:

```sh
make help
make build
make test
make check
make demo          # build, test, then open the TUI on example/
```

The bundled `example/` project contains one tracked skill whose source folder has a newer revision, so the update check has something to show.

## Project structure

```text
cmd/skillup/          entry point
internal/cli/         flag parsing and TUI launch
internal/tui/         Bubble Tea model, keys, views and wizards
internal/skill/       SKILL.md parsing and installed-skill discovery
internal/agent/       agent definitions, detection and path resolution
internal/lock/        lockfile and config read/write, folder hashing
internal/source/      source parsing, fetching, archives and well-known discovery
internal/pipeline/    background discovery and update-check events
internal/manager/     install, remove, update, restore, find, use, init, sync
```
