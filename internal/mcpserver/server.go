package mcpserver

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"time"
)

// Tool is one capability exposed to the model.
//
// The handler gets the already-decoded arguments and returns either a result or
// an error. An error becomes a tool-level failure (isError), not a protocol
// error: MCP clients show it to the model, which is what we want.
type Tool struct {
	Name        string
	Title       string
	Description string
	Schema      map[string]any
	Handler     func(context.Context, map[string]any) (*callResult, error)
}

// Server is the MCP server: a repo root, a tool registry and the stdio loop.
type Server struct {
	root    string
	version string
	tools   map[string]*Tool
	order   []string
	groupOf map[string]string // tool name -> provider name
	log     *log.Logger
	timeout time.Duration
}

// New builds a server whose file tools are confined to root.
func New(root, version string) (*Server, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	// Resolve symlinks in the root itself. On macOS /tmp and /var are links to
	// /private/..., so an unresolved root would make every path inside it look
	// like an escape attempt.
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		abs = real
	}
	if st, err := os.Stat(abs); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("root %q is not a directory", abs)
	}
	s := &Server{
		root:    abs,
		version: version,
		tools:   make(map[string]*Tool),
		groupOf: make(map[string]string),
		// stderr only: stdout is the protocol channel, and a stray log line
		// there would corrupt the stream.
		log:     log.New(os.Stderr, "fox-mcp: ", log.LstdFlags),
		timeout: 180 * time.Second,
	}
	s.registerAll()
	return s, nil
}

// Root returns the repository root every tool is confined to.
func (s *Server) Root() string { return s.root }

// registerAll loads every provider into the registry. Adding a feature means
// adding a Provider to s.providers, nothing else.
func (s *Server) registerAll() {
	for _, p := range s.providers() {
		for _, t := range p.Tools() {
			s.registerTool(p.Name(), t)
		}
	}
}

// Providers returns the registered provider names in order.
func (s *Server) Providers() []string {
	seen := make(map[string]bool, len(s.order))
	var out []string
	for _, name := range s.order {
		g := s.groupOf[name]
		if !seen[g] {
			seen[g] = true
			out = append(out, g)
		}
	}
	return out
}

// ToolsUnder returns the tool names a provider contributed, in order.
func (s *Server) ToolsUnder(group string) []string {
	var out []string
	for _, name := range s.order {
		if s.groupOf[name] == group {
			out = append(out, name)
		}
	}
	return out
}

// Tools returns the registered tool names in registration order.
func (s *Server) Tools() []string {
	out := make([]string, len(s.order))
	copy(out, s.order)
	return out
}

// registerTool adds one tool under a provider name. Duplicates panic at startup:
// a silently shadowed tool is a bug in the server, not something to recover from.
func (s *Server) registerTool(group string, t *Tool) {
	if _, dup := s.tools[t.Name]; dup {
		panic("mcpserver: duplicate tool " + t.Name)
	}
	if t.Handler == nil || t.Schema == nil {
		panic("mcpserver: tool " + t.Name + " needs a schema and a handler")
	}
	s.tools[t.Name] = t
	s.groupOf[t.Name] = group
	s.order = append(s.order, t.Name)
}

// Serve runs the stdio loop until in is closed or ctx is cancelled.
//
// MCP over stdio is newline-delimited JSON-RPC: one message per line, no
// Content-Length headers. Responses are written in request order, which is all
// a single-threaded client needs.
func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	// A single line can hold a whole tool result (a screenshot is ~15 KB of
	// base64), so the buffer is generous rather than the default 4 KB.
	br := bufio.NewReaderSize(in, 1<<20)
	enc := json.NewEncoder(out)
	for {
		line, readErr := br.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			if resp := s.HandleLine(ctx, line); resp != nil {
				if err := enc.Encode(resp); err != nil {
					return err
				}
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				return nil
			}
			return readErr
		}
	}
}

// HandleLine decodes one message and answers it. A nil response means "this was
// a notification, say nothing".
func (s *Server) HandleLine(ctx context.Context, raw json.RawMessage) *response {
	var req request
	if err := json.Unmarshal(raw, &req); err != nil {
		return &response{
			JSONRPC: JSONRPCVersion,
			Error:   &rpcError{Code: codeParse, Message: "parse error: " + err.Error()},
		}
	}
	return s.handle(ctx, &req)
}

func (s *Server) handle(ctx context.Context, req *request) (resp *response) {
	// A tool handler must never take the server down with it.
	defer func() {
		if r := recover(); r != nil {
			s.log.Printf("panic in %s: %v", req.Method, r)
			if req.isNotification() {
				resp = nil
				return
			}
			resp = s.errResponse(req.ID, codeInternal, fmt.Sprintf("internal error: %v", r))
		}
	}()

	switch req.Method {
	case "initialize":
		return s.okResponse(req.ID, s.initialize(req.Params))
	case "ping":
		return s.okResponse(req.ID, map[string]any{})
	case "tools/list":
		return s.okResponse(req.ID, map[string]any{"tools": s.toolDescriptors()})
	case "tools/call":
		return s.callTool(ctx, req)
	case "notifications/initialized", "notifications/cancelled", "initialized":
		// Notifications are fire and forget.
		return nil
	default:
		if req.isNotification() {
			return nil
		}
		return s.errResponse(req.ID, codeMethodNotFound, "unknown method: "+req.Method)
	}
}

func (s *Server) initialize(params json.RawMessage) map[string]any {
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	_ = json.Unmarshal(params, &p)

	version := proto20250618
	switch p.ProtocolVersion {
	case proto20241105, proto20250326, proto20250618:
		version = p.ProtocolVersion
	}

	return map[string]any{
		"protocolVersion": version,
		"capabilities": map[string]any{
			"tools": map[string]any{"listChanged": false},
		},
		"serverInfo": map[string]any{"name": "fox-engine", "version": s.version},
		"instructions": "Tools for developing the Fox Engine repository: read and write files, " +
			"run Go build/vet/test, search the docs, and render a frame of the demo to look at. " +
			"fox_frame returns a PNG of the running game plus a scene summary; use it to check " +
			"that a change actually looks right instead of assuming.",
	}
}

func (s *Server) toolDescriptors() []map[string]any {
	out := make([]map[string]any, 0, len(s.order))
	for _, name := range s.order {
		t := s.tools[name]
		out = append(out, map[string]any{
			"name":        t.Name,
			"title":       t.Title,
			"description": t.Description,
			"inputSchema": t.Schema,
		})
	}
	return out
}

func (s *Server) callTool(ctx context.Context, req *request) *response {
	var p struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &p); err != nil {
		return s.errResponse(req.ID, codeInvalidParams, "invalid tools/call params: "+err.Error())
	}
	tool, ok := s.tools[p.Name]
	if !ok {
		return s.errResponse(req.ID, codeInvalidParams, "unknown tool: "+p.Name)
	}

	callCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	res, err := tool.Handler(callCtx, p.Arguments)
	if err != nil {
		res = errorResult("%s failed: %v", p.Name, err)
	}
	if res == nil {
		res = errorResult("%s returned nothing", p.Name)
	}
	if len(res.Content) == 0 {
		res.Content = []content{{Type: "text", Text: "(empty result)"}}
	}
	return s.okResponse(req.ID, res)
}

func (s *Server) okResponse(id json.RawMessage, result any) *response {
	return &response{JSONRPC: JSONRPCVersion, ID: id, Result: result}
}

func (s *Server) errResponse(id json.RawMessage, code int, msg string) *response {
	return &response{JSONRPC: JSONRPCVersion, ID: id, Error: &rpcError{Code: code, Message: msg}}
}
