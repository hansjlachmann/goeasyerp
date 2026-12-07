package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeClaude is a Messages API that keeps the last request and gives the answer the test sets
type fakeClaude struct {
	*httptest.Server
	body    map[string]any
	headers http.Header
	status  int
	answer  string
	calls   int
}

func newFakeClaude(t *testing.T) *fakeClaude {
	t.Helper()
	f := &fakeClaude{status: http.StatusOK}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls++
		if r.URL.Path != "/v1/messages" || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		f.body = nil
		_ = json.Unmarshal(raw, &f.body)
		f.headers = r.Header.Clone()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(f.status)
		_, _ = io.WriteString(w, f.answer)
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeClaude) provider(key string) Provider {
	return NewAnthropic(Config{APIKey: key, BaseURL: f.URL, HTTPClient: f.Client(), MaxRetries: -1})
}

const answerWithTool = `{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-5-5",
 "content":[{"type":"thinking","thinking":"Find the customer first.","signature":"sig1"},
            {"type":"text","text":"Looking up the customer."},
            {"type":"tool_use","id":"toolu_1","name":"list","input":{"table":"Customer","search":"Fjord"}}],
 "stop_reason":"tool_use","stop_sequence":null,
 "usage":{"input_tokens":1200,"output_tokens":80,"cache_read_input_tokens":3000,"cache_creation_input_tokens":500}}`

// A turn sends the model, effort, system blocks with the cache mark, the tools and the messages
// (a PDF as a document block), the API key only in its header; the answer's text, tool call,
// reasoning and usage come back
func TestAnthropicTurn(t *testing.T) {
	t.Setenv("ANTHROPIC_BASE_URL", "http://192.0.2.1:9") // never read
	t.Setenv("ANTHROPIC_API_KEY", "sk-from-environment")
	f := newFakeClaude(t)
	f.answer = answerWithTool
	resp, usage, err := f.provider("sk-ant-test-key").Turn(context.Background(), Request{
		Model:     "claude-opus-5-5",
		Effort:    "medium",
		MaxTokens: 16000,
		System:    []Block{Text("Engine rules"), {Type: BlockText, Text: "Skills", Cache: true}},
		Tools: []Tool{{Name: "list", Description: "List records of a table", InputSchema: map[string]any{
			"properties": map[string]any{"table": map[string]any{"type": "string"}},
			"required":   []string{"table"},
		}}},
		Messages: []Message{{Role: RoleUser, Content: []Block{
			{Type: BlockDocument, Data: []byte("%PDF-1.4 invoice"), MediaType: "application/pdf"},
			Text("A new e-mail arrived."),
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if f.headers.Get("Authorization") != "Bearer sk-ant-test-key" {
		t.Errorf("key header %q, authorization %q", f.headers.Get("X-Api-Key"), f.headers.Get("Authorization"))
	}
	raw, _ := json.Marshal(f.body)
	if strings.Contains(string(raw), "sk-ant-test-key") || strings.Contains(string(raw), "sk-from-environment") {
		t.Error("an API key is in the request body")
	}
	if f.body["model"] != "claude-opus-5-5" || f.body["max_tokens"] != float64(16000) {
		t.Errorf("model %v max_tokens %v", f.body["model"], f.body["max_tokens"])
	}
	if effort := f.body["output_config"].(map[string]any)["effort"]; effort != "medium" {
		t.Errorf("effort %v", effort)
	}
	system := f.body["system"].([]any)
	if len(system) != 2 || system[0].(map[string]any)["cache_control"] != nil || system[1].(map[string]any)["cache_control"] == nil {
		t.Errorf("system %s", raw)
	}
	tool := f.body["tools"].([]any)[0].(map[string]any)
	if tool["name"] != "list" || tool["input_schema"].(map[string]any)["required"].([]any)[0] != "table" {
		t.Errorf("tool %v", tool)
	}
	content := f.body["messages"].([]any)[0].(map[string]any)["content"].([]any)
	document := content[0].(map[string]any)
	if document["type"] != "document" || document["source"].(map[string]any)["media_type"] != "application/pdf" || document["source"].(map[string]any)["data"] != "JVBERi0xLjQgaW52b2ljZQ==" {
		t.Errorf("document %v", document)
	}

	if resp.StopReason != StopToolUse || resp.Model != "claude-opus-5-5" || len(resp.Content) != 3 {
		t.Fatalf("response %+v", resp)
	}
	if resp.Content[0].Type != BlockThinking || resp.Content[0].Signature != "sig1" || resp.Content[1].Text != "Looking up the customer." {
		t.Errorf("content %+v", resp.Content)
	}
	call := resp.Content[2]
	if call.Type != BlockToolUse || call.ToolUseID != "toolu_1" || call.ToolName != "list" || !strings.Contains(string(call.Input), `"search":"Fjord"`) {
		t.Errorf("tool call %+v", call)
	}
	if usage != (Usage{InputTokens: 1200, OutputTokens: 80, CacheReadTokens: 3000, CacheWriteTokens: 500}) {
		t.Errorf("usage %+v", usage)
	}

	// The next turn sends the answer back as it came (reasoning with its signature) and the
	// tool's result
	f.answer = `{"id":"msg_2","type":"message","role":"assistant","model":"claude-opus-5-5","content":[{"type":"text","text":"Done."}],"stop_reason":"end_turn","usage":{"input_tokens":10,"output_tokens":2}}`
	_, _, err = f.provider("sk-ant-test-key").Turn(context.Background(), Request{
		Model: "claude-opus-5-5", MaxTokens: 100,
		Messages: []Message{
			{Role: RoleUser, Content: []Block{Text("A new e-mail arrived.")}},
			{Role: RoleAssistant, Content: resp.Content},
			{Role: RoleUser, Content: []Block{{Type: BlockToolResult, ToolUseID: "toolu_1", Text: `[{"no":"C1"}]`}}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	messages := f.body["messages"].([]any)
	assistant := messages[1].(map[string]any)["content"].([]any)
	if assistant[0].(map[string]any)["signature"] != "sig1" || assistant[2].(map[string]any)["id"] != "toolu_1" {
		t.Errorf("assistant turn %v", assistant)
	}
	result := messages[2].(map[string]any)["content"].([]any)[0].(map[string]any)
	if result["type"] != "tool_result" || result["tool_use_id"] != "toolu_1" {
		t.Errorf("tool result %v", result)
	}
}

// A refused key and a busy service are told apart; the message is the service's, never the key
func TestAnthropicErrors(t *testing.T) {
	f := newFakeClaude(t)
	f.status = http.StatusUnauthorized
	f.answer = `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`
	_, _, err := f.provider("sk-ant-wrong").Turn(context.Background(), Request{Model: "claude-opus-5-5", MaxTokens: 10, Messages: []Message{{Role: RoleUser, Content: []Block{Text("Hi")}}}})
	var llmErr *Error
	if !errors.Is(err, ErrKeyRefused) || !errors.As(err, &llmErr) || llmErr.StatusCode != 401 || llmErr.Message != "invalid x-api-key" || strings.Contains(err.Error(), "sk-ant-wrong") {
		t.Errorf("401: %v", err)
	}

	f.status = 529
	f.answer = `{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`
	_, _, err = f.provider("sk-ant-test").Turn(context.Background(), Request{Model: "claude-opus-5-5", MaxTokens: 10, Messages: []Message{{Role: RoleUser, Content: []Block{Text("Hi")}}}})
	if !errors.Is(err, ErrBusy) || errors.Is(err, ErrKeyRefused) {
		t.Errorf("529: %v", err)
	}

	f.status = http.StatusBadRequest
	f.answer = `{"type":"error","error":{"type":"invalid_request_error","message":"model: unknown model"}}`
	_, _, err = f.provider("sk-ant-test").Turn(context.Background(), Request{Model: "claude-nothing", MaxTokens: 10, Messages: []Message{{Role: RoleUser, Content: []Block{Text("Hi")}}}})
	if !errors.As(err, &llmErr) || llmErr.StatusCode != 400 || errors.Is(err, ErrBusy) || err.Error() != "the AI service answered 400: model: unknown model" {
		t.Errorf("400: %v", err)
	}
}

// The server's own HTTP client never connects to itself (loopback), however the address is
// written; the fake service on 127.0.0.1 is refused
func TestCheckedClientRefusesLoopback(t *testing.T) {
	f := newFakeClaude(t)
	f.answer = answerWithTool
	p := NewAnthropic(Config{APIKey: "sk-ant-test", BaseURL: f.URL, MaxRetries: -1})
	_, _, err := p.Turn(context.Background(), Request{Model: "claude-opus-5-5", MaxTokens: 10, Messages: []Message{{Role: RoleUser, Content: []Block{Text("Hi")}}}})
	var refused *AddressRefusedError
	if !errors.As(err, &refused) || f.calls != 0 {
		t.Fatalf("loopback: %v (%d calls)", err, f.calls)
	}
	if !strings.Contains(err.Error(), "loopback") {
		t.Errorf("message %q", err.Error())
	}
}
