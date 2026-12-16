package mcpserver

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
)

// This file is the wire format of the Model Context Protocol (MCP), written out
// by hand on purpose: the server is the only place that needs it, the spec is
// small, and adding an SDK dependency for five message shapes would contradict
// the project's "no dependency we cannot justify" rule.

// JSONRPCVersion is the only version this server speaks.
const JSONRPCVersion = "2.0"

// Protocol versions we accept. We echo whatever the client asks for when we know
// it, so older clients keep working; anything unknown gets the newest we support.
const (
	proto20241105 = "2024-11-05"
	proto20250326 = "2025-03-26"
	proto20250618 = "2025-06-18"
)

// JSON-RPC error codes from the spec.
const (
	codeParse          = -32700
	codeInvalidRequest = -32600
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
	codeInternal       = -32603
)

// request is one JSON-RPC message from the client. A missing ID makes it a
// notification, which must not be answered.
type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

func (r *request) isNotification() bool { return len(r.ID) == 0 }

// response is one JSON-RPC message back to the client.
type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// content is one block of a tool result. Text is the common case; image lets a
// tool hand back a screenshot the model can actually look at.
type content struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	Data     string `json:"data,omitempty"`
	MIMEType string `json:"mimeType,omitempty"`
}

// callResult is what tools/call returns.
type callResult struct {
	Content []content `json:"content"`
	IsError bool      `json:"isError,omitempty"`
}

// textResult is the shorthand used by most tools.
func textResult(format string, args ...any) *callResult {
	return &callResult{Content: []content{{Type: "text", Text: fmt.Sprintf(format, args...)}}}
}

// errorResult reports a tool-level failure: the call itself worked, the tool
// refused or failed, and the model is expected to read the reason and try again.
func errorResult(format string, args ...any) *callResult {
	return &callResult{IsError: true, Content: []content{{Type: "text", Text: fmt.Sprintf(format, args...)}}}
}

// imageResult attaches a base64 PNG plus a text caption.
func imageResult(caption string, png []byte) *callResult {
	return &callResult{Content: []content{
		{Type: "text", Text: caption},
		{Type: "image", Data: base64.StdEncoding.EncodeToString(png), MIMEType: "image/png"},
	}}
}
