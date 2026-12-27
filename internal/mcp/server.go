package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"

	"github.com/Uhudsavasindankacanokcu2/briefmap/internal/graph"
	"github.com/Uhudsavasindankacanokcu2/briefmap/internal/slice"
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Serve runs a stdio JSON-RPC 2.0 MCP server exposing briefmap tools.
func Serve(root string, version string, in io.Reader, out io.Writer) error {
	br := bufio.NewReader(in)
	bw := bufio.NewWriter(out)

	for {
		payload, framed, err := readMessage(br)
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if len(strings.TrimSpace(string(payload))) == 0 {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			continue
		}
		// Notifications without an ID get no reply.
		if len(req.ID) == 0 || string(req.ID) == "null" {
			continue
		}
		resp := HandleRequest(root, version, req)
		if err := writeMessage(bw, resp, framed); err != nil {
			return err
		}
	}
}

// HandleRequest processes a single MCP JSON-RPC request.
func HandleRequest(root, version string, req rpcRequest) rpcResponse {
	resp := rpcResponse{JSONRPC: "2.0", ID: req.ID}
	switch req.Method {
	case "initialize":
		resp.Result = map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "briefmap", "version": version},
		}
	case "ping":
		resp.Result = map[string]any{}
	case "tools/list":
		resp.Result = map[string]any{
			"tools": []map[string]any{
				{
					"name":        "briefmap_slice",
					"description": "Return a token-budgeted context slice (focal code + 1-hop callers/callees + covering tests) for a symbol, query, or file:line anchor.",
					"inputSchema": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"query":  map[string]any{"type": "string", "description": "Symbol name, natural-language query, or file:line anchor"},
							"budget": map[string]any{"type": "integer", "description": "Maximum token budget (default 4000)"},
							"dir":    map[string]any{"type": "string", "description": "Optional repository root override"},
						},
						"required": []string{"query"},
					},
				},
				{
					"name":        "briefmap_trace",
					"description": "Parse a Go/Rust/Python/Node stack trace and return a token-budgeted slice of the implicated functions and their callers.",
					"inputSchema": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"trace":  map[string]any{"type": "string", "description": "Raw stack trace or panic text"},
							"budget": map[string]any{"type": "integer", "description": "Maximum token budget (default 4000)"},
							"dir":    map[string]any{"type": "string"},
						},
						"required": []string{"trace"},
					},
				},
				{
					"name":        "briefmap_impact",
					"description": "Compute reverse-call blast radius, affected callers, covering tests, and uncovered high-branch symbols (optionally as a Mermaid flowchart TD diagram).",
					"inputSchema": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"symbol":  map[string]any{"type": "string", "description": "Symbol name to analyze"},
							"depth":   map[string]any{"type": "integer", "description": "Caller traversal depth (default 2)"},
							"mermaid": map[string]any{"type": "boolean", "description": "Emit Mermaid flowchart TD diagram instead of JSON"},
							"dir":     map[string]any{"type": "string"},
						},
						"required": []string{"symbol"},
					},
				},
				{
					"name":        "briefmap_map",
					"description": "Generate a PageRank-ranked repository skeleton within an exact token budget.",
					"inputSchema": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"budget": map[string]any{"type": "integer", "description": "Maximum token budget (default 2000)"},
							"dir":    map[string]any{"type": "string"},
						},
					},
				},
				{
					"name":        "briefmap_diff",
					"description": "Build a token-budgeted code-review slice from uncommitted changes, staged diff, or a git ref range with 1-hop callers and uncovered-branch alerts.",
					"inputSchema": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"git_ref": map[string]any{"type": "string", "description": "Optional git diff range (e.g. main..HEAD)"},
							"staged":  map[string]any{"type": "boolean", "description": "Use staged git diff (--cached)"},
							"budget":  map[string]any{"type": "integer", "description": "Maximum token budget (default 4000)"},
							"dir":     map[string]any{"type": "string"},
						},
					},
				},
			},
		}
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			resp.Error = &rpcError{Code: -32602, Message: "invalid params: " + err.Error()}
			return resp
		}
		dir := root
		if d, ok := p.Arguments["dir"].(string); ok && strings.TrimSpace(d) != "" {
			dir = d
		}
		g, err := graph.Build(dir)
		if err != nil {
			resp.Error = &rpcError{Code: -32000, Message: err.Error()}
			return resp
		}
		text, err := callTool(g, p.Name, p.Arguments)
		if err != nil {
			resp.Error = &rpcError{Code: -32602, Message: err.Error()}
			return resp
		}
		resp.Result = map[string]any{
			"content": []map[string]any{{"type": "text", "text": text}},
		}
	default:
		resp.Error = &rpcError{Code: -32601, Message: "method not found: " + req.Method}
	}
	return resp
}

func callTool(g *graph.Graph, name string, args map[string]any) (string, error) {
	budget := intArg(args, "budget", 4000)
	switch name {
	case "briefmap_slice":
		q, _ := args["query"].(string)
		if strings.TrimSpace(q) == "" {
			return "", fmt.Errorf("query is required")
		}
		ranked := g.QueryRank(q, 24)
		pkt := slice.BuildSlice(g, q, ranked, budget)
		return slice.RenderMarkdown(pkt), nil

	case "briefmap_trace":
		trace, _ := args["trace"].(string)
		frames := g.ParseTrace(trace)
		var ranked []graph.RankedSymbol
		seen := make(map[string]bool)
		for i, fr := range frames {
			if fr.SymbolID == "" || seen[fr.SymbolID] {
				continue
			}
			if sym := g.Index.SymbolByID[fr.SymbolID]; sym != nil {
				seen[fr.SymbolID] = true
				ranked = append(ranked, graph.RankedSymbol{
					Symbol: *sym,
					Score:  float64(100 - i*5),
					Reason: fmt.Sprintf("stack frame %s:%d", fr.RepoFile, fr.Line),
				})
			}
		}
		pkt := slice.BuildSlice(g, "stack-trace", ranked, budget)
		return slice.RenderMarkdown(pkt), nil

	case "briefmap_impact":
		symName, _ := args["symbol"].(string)
		depth := intArg(args, "depth", 2)
		ids := g.SymbolsByNm[symName]
		if len(ids) == 0 {
			for _, r := range g.QueryRank(symName, 3) {
				ids = append(ids, r.Symbol.ID)
			}
		}
		rep := g.Impact(ids, depth)
		if asMermaid, ok := args["mermaid"].(bool); ok && asMermaid {
			return slice.RenderImpactMermaid(rep), nil
		}
		raw, _ := json.MarshalIndent(rep, "", "  ")
		return string(raw), nil

	case "briefmap_map":
		b := intArg(args, "budget", 2000)
		text, _, _ := slice.BuildRepoMap(g, b)
		return text, nil

	case "briefmap_diff":
		gitArgs := []string{"-C", g.Index.Root, "diff", "--unified=2"}
		if staged, ok := args["staged"].(bool); ok && staged {
			gitArgs = append(gitArgs, "--cached")
		} else if ref, ok := args["git_ref"].(string); ok && strings.TrimSpace(ref) != "" {
			gitArgs = append(gitArgs, ref)
		}
		out, err := exec.Command("git", gitArgs...).Output()
		if err != nil {
			return "", fmt.Errorf("git diff failed: %w", err)
		}
		dp := slice.BuildDiffPacket(g, "git-diff", string(out), budget)
		return slice.RenderDiffMarkdown(dp), nil

	default:
		return "", fmt.Errorf("unknown tool: %s", name)
	}
}

func intArg(args map[string]any, key string, def int) int {
	if v, ok := args[key]; ok {
		switch n := v.(type) {
		case float64:
			if n > 0 {
				return int(n)
			}
		case int:
			if n > 0 {
				return n
			}
		}
	}
	return def
}

func readMessage(r *bufio.Reader) ([]byte, bool, error) {
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return nil, false, err
		}
		trim := strings.TrimSpace(line)
		if trim == "" {
			continue
		}
		if strings.HasPrefix(trim, "{") {
			return []byte(trim), false, nil
		}
		if strings.HasPrefix(strings.ToLower(trim), "content-length:") {
			val := strings.TrimSpace(trim[len("content-length:"):])
			n, err := strconv.Atoi(val)
			if err != nil || n < 0 || n > 16<<20 {
				return nil, true, fmt.Errorf("invalid Content-Length: %q", val)
			}
			for {
				hdr, err := r.ReadString('\n')
				if err != nil {
					return nil, true, err
				}
				if strings.TrimSpace(hdr) == "" {
					break
				}
			}
			buf := make([]byte, n)
			if _, err := io.ReadFull(r, buf); err != nil {
				return nil, true, err
			}
			return buf, true, nil
		}
	}
}

func writeMessage(w *bufio.Writer, resp rpcResponse, framed bool) error {
	data, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	if framed {
		if _, err := fmt.Fprintf(w, "Content-Length: %d\r\n\r\n", len(data)); err != nil {
			return err
		}
		if _, err := w.Write(data); err != nil {
			return err
		}
	} else {
		if _, err := w.Write(data); err != nil {
			return err
		}
		if err := w.WriteByte('\n'); err != nil {
			return err
		}
	}
	return w.Flush()
}
