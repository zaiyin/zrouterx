// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package executor

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	json "encoding/json/v2"
)

func TestForwardArenaAIUsesChatModality(t *testing.T) {
	SetWebExecutorsEnabled(true)
	defer SetWebExecutorsEnabled(false)

	var capturedBody []byte
	var capturedCookie, capturedAuth string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var err error
		capturedBody, err = io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("reading upstream body: %v", err)
		}
		capturedCookie = r.Header.Get("Cookie")
		capturedAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"text\":\"mock hi\"}\n\n"))
	}))
	defer upstream.Close()

	req := &Request{
		APIKey: "test-arena-token",
		Client: upstream.Client(),
		Body:   []byte(`{"model":"arena-ai/gpt-5.5-instant","messages":[{"role":"user","content":"Hi"}]}`),
		ConnData: map[string]any{
			"baseUrl": upstream.URL,
		},
	}

	rec := httptest.NewRecorder()
	if err := ForwardArenaAI(rec, req); err != nil {
		t.Fatalf("ForwardArenaAI() error = %v", err)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", rec.Code, rec.Body.String())
	}

	var payload map[string]any
	if err := json.Unmarshal(capturedBody, &payload); err != nil {
		t.Fatalf("upstream body is not JSON: %v", err)
	}
	// "text" was rejected by the upstream Zod schema (live HTTP 400,
	// 2026-12-06): modality must be one of auto | chat | webdev | search |
	// image | p2l | video | audio.
	if got := payload["modality"]; got != "chat" {
		t.Errorf("modality = %v, want chat", got)
	}
	if got := payload["modelAId"]; got != "019e71ea-1e1d-740f-9c2d-dab5869ff108" {
		t.Errorf("modelAId = %v, want the gpt-5.5-instant UUID", got)
	}
	// A bare userMessage object is rejected for a new conversation (live
	// HTTP 400 "'direct' mode is not allowed when starting a new
	// conversation", 2026-12-07): the payload must carry the full messages
	// array (user turn + assistant placeholder) instead.
	if _, ok := payload["userMessage"]; ok {
		t.Errorf("payload has userMessage, want the messages array only")
	}
	msgs, ok := payload["messages"].([]any)
	if !ok {
		t.Fatalf("messages = %T, want []any", payload["messages"])
	}
	if len(msgs) != 2 {
		t.Fatalf("len(messages) = %d, want 2", len(msgs))
	}
	userMsg, ok := msgs[0].(map[string]any)
	if !ok {
		t.Fatalf("messages[0] = %T, want map", msgs[0])
	}
	if got := userMsg["role"]; got != "user" {
		t.Errorf("messages[0].role = %v, want user", got)
	}
	if got, _ := userMsg["content"].(string); !strings.Contains(got, "Hi") {
		t.Errorf("messages[0].content = %q, want it to contain the prompt", got)
	}
	if got := userMsg["evaluationSessionId"]; got != payload["id"] {
		t.Errorf("messages[0].evaluationSessionId = %v, want the session id %v", got, payload["id"])
	}
	if got, _ := userMsg["parentMessageIds"].([]any); len(got) != 0 {
		t.Errorf("messages[0].parentMessageIds = %v, want empty", got)
	}
	if got := userMsg["modelId"]; got != nil {
		t.Errorf("messages[0].modelId = %v, want null", got)
	}
	asstMsg, ok := msgs[1].(map[string]any)
	if !ok {
		t.Fatalf("messages[1] = %T, want map", msgs[1])
	}
	if got := asstMsg["role"]; got != "assistant" {
		t.Errorf("messages[1].role = %v, want assistant", got)
	}
	if got := asstMsg["modelId"]; got != "019e71ea-1e1d-740f-9c2d-dab5869ff108" {
		t.Errorf("messages[1].modelId = %v, want the gpt-5.5-instant UUID", got)
	}
	parents, _ := asstMsg["parentMessageIds"].([]any)
	if len(parents) != 1 || parents[0] != payload["userMessageId"] {
		t.Errorf("messages[1].parentMessageIds = %v, want [userMessageId]", parents)
	}
	if got := asstMsg["evaluationSessionId"]; got != payload["id"] {
		t.Errorf("messages[1].evaluationSessionId = %v, want the session id %v", got, payload["id"])
	}
	if got := asstMsg["content"]; got != "" {
		t.Errorf("messages[1].content = %v, want empty placeholder", got)
	}
	if capturedCookie != "evaluation_session=test-arena-token; agentic_session=test-arena-token" {
		t.Errorf("Cookie = %q", capturedCookie)
	}
	if capturedAuth != "Bearer test-arena-token" {
		t.Errorf("Authorization = %q", capturedAuth)
	}
	if !strings.Contains(rec.Body.String(), "mock hi") {
		t.Errorf("response body = %s, want mock hi", rec.Body.String())
	}
}
