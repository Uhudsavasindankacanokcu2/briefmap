package mcp

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMCPServeLineAndFramed(t *testing.T) {
	dir := t.TempDir()
	src := "package sample\n\nfunc Hello(name string) string { return name }\n"
	if err := os.WriteFile(filepath.Join(dir, "sample.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	// Test Content-Length framing.
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"briefmap_slice","arguments":{"query":"Hello","budget":800}}}`
	framedIn := fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(body), body)
	var out bytes.Buffer
	if err := Serve(dir, "v1.0.0", strings.NewReader(framedIn), &out); err != nil {
		t.Fatalf("Serve framed failed: %v", err)
	}
	if !strings.Contains(out.String(), "Content-Length:") || !strings.Contains(out.String(), "Hello") {
		t.Fatalf("unexpected framed output: %s", out.String())
	}
}
