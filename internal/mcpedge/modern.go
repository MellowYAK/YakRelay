package mcpedge

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"
)

const modernVersion = "2026-07-28"
const legacyVersion = "2025-06-18"

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   json.RawMessage `json:"error"`
}

// modernTools bridges the 2026 stateless tool methods to an approved legacy
// MCP origin. Each request gets a short-lived native session. All network I/O
// still uses the pinned, exact-route pilot handler and its bridge credential.
func modernTools(w http.ResponseWriter, r *http.Request, upstream http.Handler, path, bridge string) {
	if r.Method != http.MethodPost || r.Header.Get("Mcp-Session-Id") != "" || r.Header.Get("Mcp-Protocol-Version") != modernVersion || r.ContentLength > 131072 {
		http.Error(w, "unsupported MCP protocol request", http.StatusBadRequest)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 131073))
	if err != nil || len(body) > 131072 {
		http.Error(w, "invalid MCP request body", http.StatusRequestEntityTooLarge)
		return
	}
	var request rpcRequest
	if json.Unmarshal(body, &request) != nil || request.JSONRPC != "2.0" || len(request.ID) == 0 || request.Method == "" {
		http.Error(w, "invalid MCP request", http.StatusBadRequest)
		return
	}
	var params map[string]json.RawMessage
	if json.Unmarshal(request.Params, &params) != nil {
		http.Error(w, "invalid MCP parameters", http.StatusBadRequest)
		return
	}
	var meta map[string]json.RawMessage
	if json.Unmarshal(params["_meta"], &meta) != nil {
		http.Error(w, "missing MCP metadata", http.StatusBadRequest)
		return
	}
	var version string
	if json.Unmarshal(meta["io.modelcontextprotocol/protocolVersion"], &version) != nil || version != modernVersion || r.Header.Get("Mcp-Method") != "" && r.Header.Get("Mcp-Method") != request.Method {
		http.Error(w, "MCP protocol mismatch", http.StatusBadRequest)
		return
	}
	if request.Method != "server/discover" && request.Method != "tools/list" && request.Method != "tools/call" {
		writeRPC(w, request.ID, nil, map[string]any{"code": -32601, "message": "Method not supported by approved legacy origin"})
		return
	}
	log.Printf("component=mcp_bridge event=request_start method=%s", request.Method)
	init, session, err := legacyInitialize(r.Context(), upstream, path, bridge)
	if err != nil {
		log.Print("component=mcp_bridge event=initialize_failed")
		nativeFailure(w, err)
		return
	}
	if session != "" {
		defer legacyClose(upstream, path, bridge, session)
	}
	var initResult struct {
		Capabilities map[string]json.RawMessage `json:"capabilities"`
		ServerInfo   map[string]any             `json:"serverInfo"`
	}
	if json.Unmarshal(init.Result, &initResult) != nil {
		http.Error(w, "invalid approved MCP origin response", http.StatusBadGateway)
		return
	}
	if request.Method == "server/discover" {
		capabilities := map[string]any{}
		if _, ok := initResult.Capabilities["tools"]; ok {
			capabilities["tools"] = map[string]any{}
		}
		info := initResult.ServerInfo
		if info == nil {
			info = map[string]any{"name": "Approved MCP origin", "version": "unknown"}
		}
		writeRPC(w, request.ID, map[string]any{"resultType": "complete", "supportedVersions": []string{modernVersion}, "capabilities": capabilities, "_meta": map[string]any{"io.modelcontextprotocol/serverInfo": info}, "ttlMs": 0, "cacheScope": "private"}, nil)
		return
	}
	if err := legacyNotify(r.Context(), upstream, path, bridge, session); err != nil {
		log.Print("component=mcp_bridge event=notification_failed")
		nativeFailure(w, err)
		return
	}
	legacyParams := map[string]json.RawMessage{}
	switch request.Method {
	case "tools/list":
		if cursor, ok := params["cursor"]; ok {
			legacyParams["cursor"] = cursor
		}
	case "tools/call":
		if _, ok := initResult.Capabilities["tools"]; !ok {
			writeRPC(w, request.ID, nil, map[string]any{"code": -32601, "message": "Approved origin does not offer tools"})
			return
		}
		for _, key := range []string{"name", "arguments"} {
			if value, ok := params[key]; ok {
				legacyParams[key] = value
			}
		}
		var name string
		if json.Unmarshal(legacyParams["name"], &name) != nil || name == "" || len(name) > 256 {
			http.Error(w, "invalid MCP tool", http.StatusBadRequest)
			return
		}
	}
	payload, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": "yakrelay-bridge", "method": request.Method, "params": legacyParams})
	response, _, err := legacyExchange(r.Context(), upstream, path, bridge, payload, session)
	if err != nil {
		log.Print("component=mcp_bridge event=tool_exchange_failed")
		nativeFailure(w, err)
		return
	}
	if len(response.Error) > 0 {
		writeRPC(w, request.ID, nil, json.RawMessage(response.Error))
		return
	}
	var result map[string]json.RawMessage
	if json.Unmarshal(response.Result, &result) != nil {
		http.Error(w, "invalid approved MCP origin response", http.StatusBadGateway)
		return
	}
	result["resultType"] = json.RawMessage(`"complete"`)
	if request.Method == "tools/list" {
		result["ttlMs"] = json.RawMessage(`0`)
		result["cacheScope"] = json.RawMessage(`"private"`)
	}
	writeRPC(w, request.ID, result, nil)
}

type nativeHTTPError struct{ status int }

func (e nativeHTTPError) Error() string { return fmt.Sprintf("native HTTP %d", e.status) }
func nativeFailure(w http.ResponseWriter, err error) {
	var native nativeHTTPError
	if errors.As(err, &native) && (native.status == 401 || native.status == 403) {
		http.Error(w, "Local MCP denied access. Configure the existing native bearer token in YakRelay and reconnect.", http.StatusBadGateway)
		return
	}
	http.Error(w, "approved MCP origin unavailable", http.StatusBadGateway)
}

func legacyInitialize(ctx context.Context, h http.Handler, path, bridge string) (rpcResponse, string, error) {
	payload := []byte(`{"jsonrpc":"2.0","id":"yakrelay-init","method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"YakRelay compatibility bridge","version":"1"}}}`)
	return legacyExchange(ctx, h, path, bridge, payload, "")
}

func legacyNotify(ctx context.Context, h http.Handler, path, bridge, session string) error {
	request := httptest.NewRequestWithContext(ctx, http.MethodPost, path, strings.NewReader(`{"jsonrpc":"2.0","method":"notifications/initialized"}`))
	request.Header.Set("Authorization", "Bearer "+bridge)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.Header.Set("Mcp-Protocol-Version", legacyVersion)
	if session != "" {
		request.Header.Set("Mcp-Session-Id", session)
	}
	recorder := httptest.NewRecorder()
	h.ServeHTTP(recorder, request)
	if recorder.Code < 200 || recorder.Code >= 300 {
		log.Printf("component=mcp_bridge event=native_notification_rejected status=%d", recorder.Code)
		return nativeHTTPError{recorder.Code}
	}
	return nil
}

func legacyClose(h http.Handler, path, bridge, session string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	request := httptest.NewRequestWithContext(ctx, http.MethodDelete, path, nil)
	request.Header.Set("Authorization", "Bearer "+bridge)
	request.Header.Set("Mcp-Protocol-Version", legacyVersion)
	request.Header.Set("Mcp-Session-Id", session)
	h.ServeHTTP(httptest.NewRecorder(), request)
}

func legacyExchange(ctx context.Context, h http.Handler, path, bridge string, payload []byte, session string) (rpcResponse, string, error) {
	request := httptest.NewRequestWithContext(ctx, http.MethodPost, path, bytes.NewReader(payload))
	request.Header.Set("Authorization", "Bearer "+bridge)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.Header.Set("Mcp-Protocol-Version", legacyVersion)
	if session != "" {
		request.Header.Set("Mcp-Session-Id", session)
	}
	recorder := httptest.NewRecorder()
	h.ServeHTTP(recorder, request)
	log.Printf("component=mcp_bridge event=native_exchange_end status=%d", recorder.Code)
	if recorder.Code != http.StatusOK {
		return rpcResponse{}, "", nativeHTTPError{recorder.Code}
	}
	if recorder.Body.Len() > 2097152 {
		return rpcResponse{}, "", errors.New("native response exceeds limit")
	}
	data := recorder.Body.Bytes()
	if strings.HasPrefix(recorder.Header().Get("Content-Type"), "text/event-stream") {
		scanner := bufio.NewScanner(bytes.NewReader(data))
		scanner.Buffer(make([]byte, 4096), 2097152)
		data = nil
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "data: ") {
				data = []byte(strings.TrimPrefix(line, "data: "))
				break
			}
		}
		if scanner.Err() != nil {
			return rpcResponse{}, "", scanner.Err()
		}
	}
	var response rpcResponse
	if json.Unmarshal(data, &response) != nil || response.JSONRPC != "2.0" || len(response.Result) == 0 && len(response.Error) == 0 {
		return rpcResponse{}, "", errors.New("invalid native MCP response")
	}
	return response, recorder.Header().Get("Mcp-Session-Id"), nil
}

func writeRPC(w http.ResponseWriter, id json.RawMessage, result, rpcErr any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Mcp-Protocol-Version", modernVersion)
	w.Header().Set("Cache-Control", "no-store")
	response := map[string]any{"jsonrpc": "2.0", "id": id}
	if rpcErr != nil {
		response["error"] = rpcErr
	} else {
		response["result"] = result
	}
	_ = json.NewEncoder(w).Encode(response)
}

// ModernTools exposes the existing compatibility bridge to an authenticated
// dynamic route. Its upstream handler is supplied only after resource authorization.
func ModernTools(w http.ResponseWriter, r *http.Request, h http.Handler, path, bridge string) {
	modernTools(w, r, h, path, bridge)
}
