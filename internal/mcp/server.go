// Package mcp implements the optional stdio MCP server exposing the command
// surface as tools. The registry decides which tools a server offers.
package mcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/abn/coprctl/internal/cerr"
)

// Tool is an MCP tool definition.
type Tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Tier        string         `json:"tier,omitempty"`
}

// Registry provides the tool list for the server.
type Registry interface {
	Tools() []Tool
}

// Server is a minimal stdio JSON-RPC MCP server.
type Server struct {
	In  io.Reader
	Out io.Writer
	Reg Registry
	// Call executes a tool by name and returns its output as separate blocks,
	// which may be set alongside an error. Numbers in arguments are json.Number.
	Call func(name string, arguments map[string]any) ([]string, error)
}

// Serve runs the server until EOF on stdin.
func (s *Server) Serve() error {
	sc := bufio.NewScanner(s.In)
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var req request
		if err := json.Unmarshal(line, &req); err != nil {
			continue
		}
		if err := s.handle(req); err != nil {
			return err
		}
	}
	return sc.Err()
}

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (s *Server) respond(id json.RawMessage, result any) error {
	return json.NewEncoder(s.Out).Encode(response{JSONRPC: "2.0", ID: id, Result: result})
}

func (s *Server) respondError(id json.RawMessage, code int, msg string) error {
	return json.NewEncoder(s.Out).Encode(response{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: msg}})
}

func (s *Server) handle(req request) error {
	if len(req.ID) == 0 || string(req.ID) == "null" {
		return nil // never respond to a notification
	}
	switch req.Method {
	case "initialize":
		return s.respond(req.ID, map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "coprctl", "version": "0.1.0"},
		})
	case "tools/list":
		if s.Reg == nil {
			return s.respond(req.ID, map[string]any{"tools": []Tool{}})
		}
		return s.respond(req.ID, map[string]any{"tools": s.Reg.Tools()})
	case "tools/call":
		return s.handleCall(req)
	default:
		return s.respondError(req.ID, -32601, fmt.Sprintf("method not found: %s", req.Method))
	}
}

func (s *Server) handleCall(req request) error {
	var params struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	dec := json.NewDecoder(bytes.NewReader(req.Params))
	dec.UseNumber()
	if err := dec.Decode(&params); err != nil {
		return s.respondError(req.ID, -32602, "invalid arguments")
	}
	if params.Name == "" {
		return s.respondError(req.ID, -32602, "missing tool name")
	}
	if s.Call == nil {
		return s.respondError(req.ID, -32602, fmt.Sprintf("tool %q not executable in this mode", params.Name))
	}
	out, err := s.Call(params.Name, params.Arguments)
	content := []textContent{}
	for _, text := range out {
		content = append(content, textContent{"text", text})
	}
	if err == nil {
		return s.respond(req.ID, map[string]any{"content": content})
	}
	// A failed command is a tool result, not a protocol error, so the model
	// sees what it printed as well as why it failed.
	content = append(content, textContent{"text", errorText(err)})
	return s.respond(req.ID, map[string]any{"content": content, "isError": true})
}

type textContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// errorText renders a structured error as its JSON object, like the CLI does,
// and any other error as its message.
func errorText(err error) string {
	var ce *cerr.Error
	if errors.As(err, &ce) {
		if data, jerr := json.Marshal(ce); jerr == nil {
			return string(data)
		}
	}
	return err.Error()
}
