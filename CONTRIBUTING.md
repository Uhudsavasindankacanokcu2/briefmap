# Contributing to briefmap

Keep pull requests small, self-contained, and zero-dependency (`go.mod` stays pure Go standard library).

## Development

```sh
go test -race ./...
go run ./cmd/briefmap test
go run ./cmd/briefmap bench .
```

## Guidelines

- Add a focused unit test in the package you change (`internal/parser`, `internal/graph`, `internal/slice`, `internal/mcp`).
- Never introduce external dependencies or CGO requirements.
- Verify any parser addition on real source files and check that `briefmap test` stays fast and offline.
