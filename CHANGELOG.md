# Changelog

## v1.2.0 - 2026-12-27

- Expanded polyglot structural parsing, test pairing, and stack-trace localization from 13 to 15 languages by adding Elixir (`.ex`/`.exs`, `defmodule`/`def`/`defp`/`defmacro`/`test`, `lib/` <-> `test/*_test.exs`) and Zig (`.zig`, `pub fn`/`fn`/`struct`/`enum`/`union`/`test`, `@import`) (`Closes #3`).
- Added `--mermaid` output mode to `briefmap impact` (and `mermaid` boolean argument on `briefmap_impact` MCP tool) emitting quoted `flowchart TD` blast-radius diagrams with uncovered-change styling (`Closes #4`).

## v1.1.0 — 2026-12-26

- Expanded polyglot structural parsing, test pairing, and stack-trace localization to 13 languages: added Java, Kotlin, Swift, C#, Ruby, and PHP alongside Go, Rust, TypeScript, JavaScript, Python, and C/C++.
- Added persistent incremental file-mtime/size index cache (`internal/cache`, `briefmap cache stats|clear`, `--no-cache`) stored outside the git worktree under `os.UserCacheDir()/briefmap/`.
- Added `briefmap diff` review slicer (`--staged`, `<git-ref>`, `--budget`, MCP tool `briefmap_diff`, skill `briefmap-diff`) packing diff hunks, enclosing focal functions, 1-hop caller signatures, and uncovered-branch alerts.
- Added `briefmap hook session-start` emitting host-aware cached repo skeletons for Claude Code, Codex, Copilot, CodeBuddy, and Cursor.
- Added composite GitHub Action (`action.yml`), `.pre-commit-hooks.yaml`, and `Dockerfile`.

## v1.0.0 — 2026-12-26

- Initial release of `briefmap` as a single zero-dependency Go binary.
- Polyglot structural parsers for Go (`go/ast`), Rust, TypeScript/JavaScript, Python, and C/C++.
- Call-graph resolution, PageRank structural hub scoring, BM25 + graph-boosted `slice`, multi-language stack `trace` localizer, and transitive reverse-call `impact` analyzer with uncovered complex-branch detection.
- Deterministic `bench` scoreboard measuring exact token savings and 1-hop caller recall on any repository.
- Built-in stdio JSON-RPC 2.0 `mcp` server and portable plugin/skill manifests for Antigravity CLI, Claude Code, Codex, Gemini CLI, Hermes, and Cursor.
