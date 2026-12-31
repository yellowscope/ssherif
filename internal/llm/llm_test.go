package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChatSendsRequestAndParsesToolCalls(t *testing.T) {
	var gotPath, gotAuth string
	var gotBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		data, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(data, &gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{
			"choices": [{
				"message": {
					"role": "assistant",
					"content": "",
					"tool_calls": [{
						"id": "call_1",
						"type": "function",
						"function": {"name": "run_command", "arguments": "{\"command\":\"df -h\"}"}
					}]
				},
				"finish_reason": "tool_calls"
			}]
		}`)
	}))
	t.Cleanup(server.Close)

	client := New(server.URL+"/v1", "test-model", "secret-key")
	msgs := []Message{
		{Role: "system", Content: "be helpful"},
		{Role: "user", Content: "free space"},
	}
	tools := []Tool{{
		Type: "function",
		Function: ToolDefinition{
			Name:        "run_command",
			Description: "run",
			Parameters: map[string]any{
				"type": "object",
			},
		},
	}}
	got, err := client.Chat(context.Background(), msgs, tools)
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if gotPath != "/v1/chat/completions" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotAuth != "Bearer secret-key" {
		t.Fatalf("auth = %q", gotAuth)
	}
	if gotBody["model"] != "test-model" {
		t.Fatalf("model = %#v", gotBody["model"])
	}
	if len(got.ToolCalls) != 1 || got.ToolCalls[0].Function.Name != "run_command" {
		t.Fatalf("tool calls = %#v", got.ToolCalls)
	}
	if got.ToolCalls[0].Type != "function" {
		t.Fatalf("tool type = %q", got.ToolCalls[0].Type)
	}
	if got.ToolCalls[0].Function.Arguments != `{"command":"df -h"}` {
		t.Fatalf("arguments = %q", got.ToolCalls[0].Function.Arguments)
	}
}

func TestChatParsesTextAndAcceptsCompleteEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("path = %q", r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"all clean"}}]}`)
	}))
	t.Cleanup(server.Close)

	client := New(server.URL+"/v1/chat/completions", "m", "")
	msg, err := client.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}}, nil)
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if msg.Content != "all clean" || msg.Role != "assistant" {
		t.Fatalf("message = %#v", msg)
	}
}

func TestChatReportsHTTPErrorBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":{"message":"bad model"}}`, http.StatusBadRequest)
	}))
	t.Cleanup(server.Close)

	client := New(server.URL, "m", "k")
	_, err := client.Chat(context.Background(), nil, nil)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "400") || !strings.Contains(err.Error(), "bad model") {
		t.Fatalf("err = %v", err)
	}
}

func TestChatRejectsMissingSettings(t *testing.T) {
	if _, err := New("", "m", "k").Chat(context.Background(), nil, nil); err == nil {
		t.Fatal("expected empty base URL error")
	}
	if _, err := New("http://example.test", "", "k").Chat(context.Background(), nil, nil); err == nil {
		t.Fatal("expected empty model error")
	}
}
