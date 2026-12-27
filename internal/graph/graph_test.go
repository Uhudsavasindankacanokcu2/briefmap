package graph

import (
	"os"
	"path/filepath"
	"testing"
)

func setupFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"pkg/auth/jwt.go": `package auth

// ValidateJWT parses and verifies an incoming bearer token.
func ValidateJWT(tok string) bool {
	if len(tok) < 10 {
		return false
	}
	return verifySig(tok)
}

func verifySig(tok string) bool {
	if tok[0] == 'e' && tok[1] == 'y' {
		return true
	}
	return false
}
`,
		"pkg/auth/jwt_test.go": `package auth

import "testing"

func TestValidateJWT(t *testing.T) {
	if !ValidateJWT("ey1234567890") {
		t.Fatal("failed")
	}
}
`,
		"cmd/api/server.go": `package main

import "example.com/app/pkg/auth"

func ServeAuth(header string) int {
	if auth.ValidateJWT(header) {
		return 200
	}
	return 401
}

func Router(h string) int {
	return ServeAuth(h)
}
`,
		"crates/engine/pay.rs": `pub fn compute_fee(amount: i64) -> i64 {
    if amount <= 0 || amount > 100000 {
        return 0;
    }
    amount / 50
}

pub fn settle(amount: i64) -> i64 {
    compute_fee(amount)
}
`,
		"web/client.ts": `import { formatDate } from './util';

export function buildHeader(user: string): string {
  if (!user) {
    return "";
  }
  return formatDate(user);
}
`,
		"web/util.ts": `export function formatDate(s: string): string {
  return s.trim();
}
`,
		"scripts/worker.py": `def process_job(payload):
    if not payload or len(payload) == 0:
        return False
    return validate_payload(payload)

def validate_payload(payload):
    return True
`,
	}
	for rel, content := range files {
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestPolyglotBuildAndCallGraph(t *testing.T) {
	dir := setupFixture(t)
	g, err := Build(dir)
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}
	if g.Index.TotalFiles != 7 {
		t.Fatalf("expected 7 files, got %d", g.Index.TotalFiles)
	}
	ids := g.SymbolsByNm["ValidateJWT"]
	if len(ids) != 1 {
		t.Fatalf("expected 1 ValidateJWT symbol, got %d", len(ids))
	}
	if len(g.Callers[ids[0]]) < 2 {
		t.Fatalf("expected ServeAuth and TestValidateJWT callers, got %v", g.Callers[ids[0]])
	}
	if len(g.Callees[ids[0]]) != 1 {
		t.Fatalf("expected verifySig callee, got %v", g.Callees[ids[0]])
	}
	// Verify Rust call edge compute_fee <- settle.
	feeIDs := g.SymbolsByNm["compute_fee"]
	if len(feeIDs) != 1 || len(g.Callers[feeIDs[0]]) != 1 {
		t.Fatalf("expected settle calling compute_fee, got %v", g.Callers[feeIDs[0]])
	}
}

func TestImpactTransitiveAndUncovered(t *testing.T) {
	dir := setupFixture(t)
	g, err := Build(dir)
	if err != nil {
		t.Fatal(err)
	}

	// Changing verifySig should reach ValidateJWT (hop 1) and ServeAuth (hop 2) and TestValidateJWT.
	sigIDs := g.SymbolsByNm["verifySig"]
	rep := g.Impact(sigIDs, 2)
	if len(rep.Callers) < 2 {
		t.Fatalf("expected >=2 callers for verifySig, got %+v", rep.Callers)
	}
	if len(rep.Tests) == 0 {
		t.Fatalf("expected covering TestValidateJWT for verifySig")
	}
	if len(rep.Uncovered) != 0 {
		t.Fatalf("verifySig should be covered, got uncovered: %+v", rep.Uncovered)
	}

	// compute_fee has branches >= 2 and zero tests.
	feeRep := g.Impact(g.SymbolsByNm["compute_fee"], 2)
	if len(feeRep.Uncovered) != 1 || feeRep.Uncovered[0].Name != "compute_fee" {
		t.Fatalf("expected compute_fee uncovered, got %+v", feeRep.Uncovered)
	}
}

func TestTraceParsingAcrossLanguages(t *testing.T) {
	dir := setupFixture(t)
	g, err := Build(dir)
	if err != nil {
		t.Fatal(err)
	}

	trace := `panic: runtime error
	/Users/dev/repo/pkg/auth/jwt.go:6 +0x44
File "/srv/scripts/worker.py", line 3, in process_job
    at buildHeader (/home/ci/web/client.ts:5:12)
at crates/engine/pay.rs:3:5`

	frames := g.ParseTrace(trace)
	if len(frames) != 4 {
		t.Fatalf("expected 4 resolved frames, got %d: %+v", len(frames), frames)
	}
	for _, fr := range frames {
		if fr.SymbolID == "" {
			t.Fatalf("frame %+v did not resolve enclosing symbol", fr)
		}
	}
}

func TestJavaKotlinRubyAndIncrementalCache(t *testing.T) {
	dir := t.TempDir()
	cacheDir := t.TempDir()
	t.Setenv("BRIEFMAP_CACHE_DIR", cacheDir)

	files := map[string]string{
		"src/main/java/Auth.java": `package demo;
public class Auth {
    public boolean verify(String s) {
        if (s == null || s.isEmpty()) {
            return false;
        }
        return true;
    }
}
`,
		"src/main/kotlin/Gateway.kt": `package demo
class Gateway {
    fun handle(s: String): Int {
        return if (verify(s)) 200 else 401
    }
}
`,
		"lib/billing.rb": `class Billing
  def charge(cents)
    if cents <= 0
      return false
    end
    true
  end
end
`,
	}
	for rel, body := range files {
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	g1, err := BuildWithOptions(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(g1.SymbolsByNm["verify"]) != 1 || len(g1.Callers[g1.SymbolsByNm["verify"][0]]) != 1 {
		t.Fatalf("expected Kotlin Gateway.handle calling Java Auth.verify")
	}
	if len(g1.SymbolsByNm["charge"]) != 1 {
		t.Fatalf("expected Ruby Billing#charge indexed")
	}

	// Second build must hit incremental cache cleanly and retain RawLines.
	g2, err := BuildWithOptions(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(g2.Index.Symbols) != len(g1.Index.Symbols) {
		t.Fatalf("cache reload symbol count mismatch: %d vs %d", len(g2.Index.Symbols), len(g1.Index.Symbols))
	}
	if len(g2.Index.FileByPath["src/main/java/Auth.java"].RawLines) == 0 {
		t.Fatalf("expected RawLines populated on warm cache hit")
	}

	frames := g2.ParseTrace("java.lang.IllegalStateException\n\tat demo.Auth.verify(Auth.java:4)\n\tlib/billing.rb:3:in `charge'\n")
	if len(frames) != 2 {
		t.Fatalf("expected 2 JVM+Ruby trace frames, got %d: %+v", len(frames), frames)
	}
}

func TestElixirZigParsersAndTrace(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"lib/payments.ex": `defmodule Payments do
  alias Ledger.Store
  def charge(amount) do
    if amount <= 0 do
      false
    else
      record_tx(amount)
    end
  end

  defp record_tx(amount) do
    amount > 0
  end
end
`,
		"test/payments_test.exs": `defmodule PaymentsTest do
  test "charges positive amount" do
    Payments.charge(100)
  end
end
`,
		"src/codec.zig": `const std = @import("std");

pub fn decodeFrame(buf: []const u8) bool {
    if (buf.len < 2) {
        return false;
    }
    return verifyCrc(buf);
}

fn verifyCrc(buf: []const u8) bool {
    return buf[0] == 0xAA;
}

test "decode valid" {
    _ = decodeFrame(&[_]u8{ 0xAA, 0x01 });
}
`,
	}
	for rel, body := range files {
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	g, err := BuildWithOptions(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.SymbolsByNm["charge"]) != 1 || len(g.Callers[g.SymbolsByNm["record_tx"][0]]) != 1 {
		t.Fatalf("expected Elixir charge -> record_tx call edge")
	}
	if len(g.Index.FileByPath["lib/payments.ex"].PairedTests) != 1 {
		t.Fatalf("expected lib/payments.ex paired with test/payments_test.exs")
	}
	if len(g.SymbolsByNm["decodeFrame"]) != 1 || len(g.Callers[g.SymbolsByNm["verifyCrc"][0]]) != 1 {
		t.Fatalf("expected Zig decodeFrame -> verifyCrc call edge")
	}
	frames := g.ParseTrace("  (app) lib/payments.ex:4: Payments.charge/1\n  src/codec.zig:5:9: 0x102 in decodeFrame\n")
	if len(frames) != 2 {
		t.Fatalf("expected 2 Elixir+Zig frames, got %d: %+v", len(frames), frames)
	}
}
