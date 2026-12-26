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

[Benchmarks](benchmarks/RESULTS.md) · [Security advisories](https://github.com/Uhudsavasindankacanokcu2/briefmap/security/advisories/new) · [Contributing](CONTRIBUTING.md) · [Changelog](CHANGELOG.md)

<p align="center">
  <img src="assets/terminal.svg" alt="Verbatim briefmap bench and slice output" width="880">
</p>

## Why briefmap exists

Most coding agents spend the majority of their input budget and wall-clock turns running `rg`, reading ten 700-line files in full (`20,000+` tokens), and still missing a caller two files away. Existing repo-map tools pull in Python, C `tree-sitter` bindings, or background vector-index daemons.

`briefmap` compiles to one static Go standard-library binary (`CGO_ENABLED=0`, zero external dependencies) and also installs as a native plugin/skill package for Antigravity CLI, Claude Code, Codex, Gemini CLI, Hermes, and Cursor:

1. **Exact token-budgeted context slicing (`briefmap slice`):** builds a structural symbol and call graph across Go (`go/ast`), Rust, TypeScript/JavaScript, Python, and C/C++, ranks targets with BM25 + PageRank centrality, and packs focal function bodies, compact 1-hop caller/callee signatures with call-site lines, and covering test anchors inside `--budget N` tokens (`md`, `xml`, or `json`).
2. **Stack-trace localizer (`briefmap trace`):** parses Go panics, Rust backtraces, Python tracebacks, Node/V8 frames, and C/C++ frames straight to their enclosing repository functions and callers.
3. **Blast-radius & missing-test guard (`briefmap impact`):** traverses reverse call edges (`--depth 2..3`) from uncommitted edits, `--staged`, a git diff range (`main..HEAD`), or `--symbol <name>`, lists every affected transitive caller and test command, and flags `UNCOVERED_CHANGE` when modified branching logic has no covering test.
4. **Cold-start repo skeleton (`briefmap map`):** renders a PageRank-weighted architectural map of an entire codebase inside `--budget 2000` tokens in one call.
5. **Reproducible empirical scoreboard (`briefmap bench`):** measures real full-file tokens vs `briefmap slice` tokens, 1-hop caller recall, and millisecond latency on any local repository.
6. **Built-in stdio MCP server (`briefmap mcp`):** exposes `briefmap_slice`, `briefmap_trace`, `briefmap_impact`, and `briefmap_map` over JSON-RPC 2.0 (both `Content-Length` framed and newline-delimited).

<p align="center">
  <img src="assets/console.svg" alt="briefmap call-graph slicing tiers and architecture" width="880">
</p>

## Measured savings (8 real repos, 200 focal cases)

Measured directly with `briefmap bench --budget 4000 --max-cases 25` (full breakdown in [benchmarks/RESULTS.md](benchmarks/RESULTS.md)):

| Repo | Lang | Total Tokens | Index | Full Files (med) | `briefmap slice` (med) | Context Saved | 1-Hop Caller Recall |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| `unleak` | Go | 108,737 | 32.1 ms | 30,337 tok | 970 tok | **-94.7%** | 100.0% |
| `reproof` | Rust | 77,666 | 37.0 ms | 21,674 tok | 689 tok | **-95.0%** | 100.0% |
| `unphone` | Go | 53,429 | 15.9 ms | 14,398 tok | 860 tok | **-94.7%** | 100.0% |
| `airghost` | Go | 51,213 | 19.5 ms | 9,230 tok | 784 tok | **-93.0%** | 100.0% |
| `unhack` | Go | 50,535 | 16.9 ms | 12,464 tok | 622 tok | **-92.3%** | 100.0% |
| `briefmap` | Go | 38,215 | 5.8 ms | 8,789 tok | 645 tok | **-91.7%** | 100.0% |
| `unskill` | Go | 29,549 | 10.0 ms | 7,952 tok | 868 tok | **-88.7%** | 100.0% |
| `unpipe` | Go | 21,635 | 9.4 ms | 10,005 tok | 680 tok | **-92.0%** | 100.0% |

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

# 3. Localize a panic or traceback straight to its focal functions and callers
pbpaste | briefmap trace - --budget 4000

# 4. Check blast radius and uncovered branching logic before committing
briefmap impact --staged --fail-on-uncovered
briefmap impact --symbol BuildSlice --depth 2

# 5. Benchmark token savings on your own repository
briefmap bench --budget 4000 .

# 6. Offline self-verification suite
briefmap test
```
