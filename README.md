<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/logo-dark.svg">
  <source media="(prefers-color-scheme: light)" srcset="assets/logo-light.svg">
  <img alt="briefmap" src="assets/logo-light.svg" width="460">
</picture>

Zero-dependency polyglot call-graph context slicer, stack-trace localizer, blast-radius analyzer, and stdio MCP server for AI coding agents and human engineers. Cuts agent input context by 88–95% with 100% 1-hop caller recall in under 40 ms.

[![CI](https://github.com/Uhudsavasindankacanokcu2/briefmap/actions/workflows/ci.yml/badge.svg)](https://github.com/Uhudsavasindankacanokcu2/briefmap/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Uhudsavasindankacanokcu2/briefmap?style=flat)](https://github.com/Uhudsavasindankacanokcu2/briefmap/releases)
[![Downloads](https://img.shields.io/github/downloads/Uhudsavasindankacanokcu2/briefmap/total?style=flat)](https://github.com/Uhudsavasindankacanokcu2/briefmap/releases)
[![Go](https://img.shields.io/badge/go-1.22%2B-00ADD8?logo=go&logoColor=white)](go.mod)
[![License](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

[Benchmarks](benchmarks/RESULTS.md) · [Security advisories](https://github.com/Uhudsavasindankacanokcu2/briefmap/security/advisories/new) · [Contributing](CONTRIBUTING.md) · [Changelog](CHANGELOG.md) · [Sponsor](https://github.com/sponsors/Uhudsavasindankacanokcu2)

<p align="center">
  <img src="assets/terminal.svg" alt="Verbatim briefmap bench and slice output" width="880">
</p>

## Why briefmap exists

Most coding agents spend the majority of their input budget and wall-clock turns running `rg`, reading ten 700-line files in full (`20,000+` tokens), and still missing a caller two files away. Existing repo-map tools pull in Python, C `tree-sitter` bindings, or background vector-index daemons.

`briefmap` compiles to one static Go standard-library binary (`CGO_ENABLED=0`, zero external dependencies) and also installs as a native plugin/skill package for Antigravity CLI, Claude Code, Codex, Gemini CLI, Hermes, and Cursor:

1. **Exact token-budgeted context slicing (`briefmap slice`):** builds a structural symbol and call graph across **15 languages** (Go `go/ast`, Rust, TypeScript, JavaScript, Python, C, C++, Java, Kotlin, Swift, C#, Ruby, PHP, Elixir, Zig), ranks targets with BM25 + PageRank centrality, and packs focal function bodies, compact 1-hop caller/callee signatures with call-site lines, and covering test anchors inside `--budget N` tokens (`md`, `xml`, or `json`).
2. **Diff-aware code review slicer (`briefmap diff`):** turns uncommitted changes, `--staged`, or `main..HEAD` into a single review packet combining diff hunks, enclosing focal symbols, 1-hop caller signatures, `UNCOVERED_CHANGE` alerts, and test commands.
3. **Stack-trace localizer (`briefmap trace`):** parses Go panics, Rust backtraces, Python tracebacks, Node/V8 frames, JVM (`Java`/`Kotlin`), Swift, C#, Ruby, PHP, Elixir, Zig, and C/C++ frames straight to their enclosing repository functions and callers.
4. **Blast-radius & missing-test guard (`briefmap impact`):** traverses reverse call edges (`--depth 2..3`) from uncommitted edits, `--staged`, a git diff range (`main..HEAD`), or `--symbol <name>`, lists every affected transitive caller and test command, renders PR-ready Mermaid diagrams (`--mermaid`), and flags `UNCOVERED_CHANGE` when modified branching logic has no covering test.
5. **Incremental cache & agent session hook (`briefmap cache`, `briefmap hook`):** persists mtime/size-keyed parse output outside the git worktree (`os.UserCacheDir()/briefmap/`) for **1.2–4.9 ms warm indexing**, and exposes `briefmap hook session-start` for Claude Code, Codex, Copilot, and Cursor session startup.
6. **Built-in stdio MCP server (`briefmap mcp`) & GitHub Action (`action.yml`):** exposes `briefmap_slice`, `briefmap_diff`, `briefmap_trace`, `briefmap_impact`, and `briefmap_map` over JSON-RPC 2.0 plus a composite PR blast-radius GitHub Action.

<p align="center">
  <img src="assets/console.svg" alt="briefmap call-graph slicing tiers and architecture" width="880">
</p>

## Measured savings (9 real repos, 225 focal cases)

Measured directly with `briefmap bench --budget 4000 --max-cases 25` (full breakdown in [benchmarks/RESULTS.md](benchmarks/RESULTS.md)):

| Repo | Lang | Total Tokens | Cold / Warm Index | Full Files (med) | `briefmap slice` (med) | Context Saved | 1-Hop Caller Recall |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| `unleak` | Go | 109,146 | 50.0 / **4.9 ms** | 30,337 tok | 970 tok | **-94.7%** | 100.0% |
| `reproof` | Rust | 78,013 | 44.1 / **2.6 ms** | 21,674 tok | 689 tok | **-95.0%** | 100.0% |
| `unphone` | Go | 53,852 | 22.0 / **2.6 ms** | 14,398 tok | 860 tok | **-94.7%** | 100.0% |
| `airghost` | Go | 51,636 | 25.4 / **2.4 ms** | 9,230 tok | 784 tok | **-93.0%** | 100.0% |
| `unhack` | Go | 50,954 | 28.4 / **2.2 ms** | 12,464 tok | 622 tok | **-92.3%** | 100.0% |
| `briefmap` | Go | 48,808 | 7.3 / **2.3 ms** | 11,441 tok | 753 tok | **-93.5%** | 100.0% |
| `undrift` | Rust | 30,782 | 27.6 / **1.4 ms** | 9,859 tok | 715 tok | **-92.8%** | 100.0% |
| `unskill` | Go | 29,982 | 19.4 / **1.6 ms** | 7,952 tok | 868 tok | **-88.7%** | 100.0% |
| `unpipe` | Go | 22,048 | 16.5 / **1.2 ms** | 10,005 tok | 680 tok | **-92.0%** | 100.0% |

## Install

### CLI binary

```sh
brew install Uhudsavasindankacanokcu2/tap/briefmap
```

```sh
curl -fsSL https://raw.githubusercontent.com/Uhudsavasindankacanokcu2/briefmap/main/scripts/install.sh | sh
```

```sh
go install github.com/Uhudsavasindankacanokcu2/briefmap/cmd/briefmap@latest
```

### AI agent plugins & skills

- **Antigravity CLI:** `agy plugin install https://github.com/Uhudsavasindankacanokcu2/briefmap`
- **Claude Code:** `/plugin marketplace add Uhudsavasindankacanokcu2/briefmap` then `/plugin install briefmap@briefmap`
- **Codex:** `codex plugin marketplace add Uhudsavasindankacanokcu2/briefmap && codex plugin add briefmap@briefmap`
- **Gemini CLI:** `gemini extensions install https://github.com/Uhudsavasindankacanokcu2/briefmap`
- **Cursor / Generic agents:** copy `.cursor/rules/briefmap.mdc` or `rules/AGENTS.md` and `skills/briefmap*/SKILL.md`
- **MCP clients (Claude Desktop, Cursor, Codex, Antigravity):**
  ```json
  {
    "mcpServers": {
      "briefmap": {
        "command": "briefmap",
        "args": ["mcp", "--dir", "."]
      }
    }
  }
  ```

## Quick usage

```sh
# 1. Cold-start architectural skeleton within 2000 tokens
briefmap map --budget 2000

# 2. Surgical context slice for a symbol, natural-language query, or file:line
briefmap slice "ValidateJWT" --budget 4000
briefmap slice "internal/graph/graph.go:180" --budget 3000 --format xml

# 3. Review-ready diff slice with 1-hop callers and uncovered-branch alerts
briefmap diff --staged --budget 4000

# 4. Localize a panic or traceback straight to its focal functions and callers
pbpaste | briefmap trace - --budget 4000

# 5. Check blast radius and uncovered branching logic before committing
briefmap impact --staged --fail-on-uncovered
briefmap impact --symbol BuildSlice --depth 2 --mermaid

# 6. Emit cached SessionStart skeleton for Claude Code / Codex / Cursor hooks
briefmap hook session-start --budget 1500

# 7. Benchmark cold/warm indexing and token savings on your own repository
briefmap bench --budget 4000 .
briefmap cache stats .

# 8. Offline self-verification suite
briefmap test
```

### GitHub Action

```yaml
- uses: Uhudsavasindankacanokcu2/briefmap@v1.1.0
  with:
    git-ref: HEAD~1..HEAD
    fail-on-uncovered: "true"
```
