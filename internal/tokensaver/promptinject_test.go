// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package tokensaver

import (
	json "encoding/json/v2"
	"strings"
	"testing"
)

// promptinject_test.go pins the per-model/per-combo injector (9Router Pro
// Priority 3): system prompt prepend/append and chat script across the four
// wire formats (OpenAI chat, Claude Messages native, Gemini, Responses),
// exact idempotency, and fail-open on garbage.

func decodePromptBody(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("unmarshal injected body: %v", err)
	}
	return m
}

func msgsOf(t *testing.T, m map[string]any) []any {
	t.Helper()
	arr, ok := m["messages"].([]any)
	if !ok {
		t.Fatalf("messages missing: %v", m)
	}
	return arr
}

const targetPrompt = "TARGET-PROMPT-MARKER"

var scriptTurns = []ChatScriptTurn{
	{Role: "user", Content: "SCRIPT-USER-MARKER"},
	{Role: "assistant", Content: "SCRIPT-ASSISTANT-MARKER"},
}

func TestInjectTargetSystemPromptChat(t *testing.T) {
	body := []byte(`{"model":"gpt-4o","messages":[{"role":"user","content":"hi"}]}`)

	out, did := InjectTargetSystemPrompt(body, false, targetPrompt, false)
	if !did {
		t.Fatal("append: did = false, want a new system turn")
	}
	if msgsOf(t, decodePromptBody(t, out))[0].(map[string]any)["content"] != targetPrompt {
		t.Fatalf("append body = %s, want system turn first", out)
	}

	out, did = InjectTargetSystemPrompt(body, false, targetPrompt, true)
	if !did {
		t.Fatal("prepend: did = false, want a new system turn")
	}
	if msgsOf(t, decodePromptBody(t, out))[0].(map[string]any)["content"] != targetPrompt {
		t.Fatalf("prepend body = %s, want system turn first", out)
	}

	// Prepend vs append against an existing system turn.
	body = []byte(`{"messages":[{"role":"system","content":"ORIGINAL"},{"role":"user","content":"hi"}]}`)
	out, _ = InjectTargetSystemPrompt(body, false, targetPrompt, true)
	if got := msgsOf(t, decodePromptBody(t, out))[0].(map[string]any)["content"]; got != targetPrompt+"\n\nORIGINAL" {
		t.Fatalf("prepend content = %q, want prompt first", got)
	}
	out, _ = InjectTargetSystemPrompt(body, false, targetPrompt, false)
	if got := msgsOf(t, decodePromptBody(t, out))[0].(map[string]any)["content"]; got != "ORIGINAL\n\n"+targetPrompt {
		t.Fatalf("append content = %q, want prompt last", got)
	}

	// Idempotency: injecting twice equals injecting once, both modes.
	for _, prepend := range []bool{true, false} {
		once, _ := InjectTargetSystemPrompt(body, false, targetPrompt, prepend)
		twice, did2 := InjectTargetSystemPrompt(once, false, targetPrompt, prepend)
		if did2 || string(twice) != string(once) {
			t.Fatalf("prepend=%v: second injection changed the body: %s", prepend, twice)
		}
	}
}

func TestInjectTargetSystemPromptClaude(t *testing.T) {
	body := []byte(`{"model":"claude-sonnet-4","messages":[{"role":"user","content":"hi"}]}`)
	out, did := InjectTargetSystemPrompt(body, true, targetPrompt, false)
	if !did {
		t.Fatal("did = false, want a top-level system field")
	}
	m := decodePromptBody(t, out)
	if m["system"] != targetPrompt {
		t.Fatalf("system = %v, want the prompt", m["system"])
	}
	// Prepend against an existing system string.
	body = []byte(`{"system":"ORIGINAL","messages":[{"role":"user","content":"hi"}]}`)
	out, _ = InjectTargetSystemPrompt(body, true, targetPrompt, true)
	if decodePromptBody(t, out)["system"] != targetPrompt+"\n\nORIGINAL" {
		t.Fatalf("prepend system = %v", decodePromptBody(t, out)["system"])
	}
	// Idempotency on the Claude wire.
	once, _ := InjectTargetSystemPrompt(body, true, targetPrompt, true)
	if twice, did := InjectTargetSystemPrompt(once, true, targetPrompt, true); did || string(twice) != string(once) {
		t.Fatalf("second Claude injection changed the body: %s", twice)
	}
}

func TestInjectTargetSystemPromptGemini(t *testing.T) {
	body := []byte(`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`)
	out, did := InjectTargetSystemPrompt(body, false, targetPrompt, false)
	if !did {
		t.Fatal("did = false, want a systemInstruction")
	}
	m := decodePromptBody(t, out)
	si := m["systemInstruction"].(map[string]any)
	parts := si["parts"].([]any)
	if len(parts) != 1 || parts[0].(map[string]any)["text"] != targetPrompt {
		t.Fatalf("systemInstruction = %v, want one part with the prompt", si)
	}
	// Prepend puts the prompt before an existing part.
	body = []byte(`{"systemInstruction":{"parts":[{"text":"ORIGINAL"}]},"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`)
	out, _ = InjectTargetSystemPrompt(body, false, targetPrompt, true)
	parts = decodePromptBody(t, out)["systemInstruction"].(map[string]any)["parts"].([]any)
	if len(parts) != 2 || parts[0].(map[string]any)["text"] != targetPrompt || parts[1].(map[string]any)["text"] != "ORIGINAL" {
		t.Fatalf("prepend parts = %v, want prompt first", parts)
	}
	once, _ := InjectTargetSystemPrompt(body, false, targetPrompt, true)
	if twice, did := InjectTargetSystemPrompt(once, false, targetPrompt, true); did || string(twice) != string(once) {
		t.Fatalf("second Gemini injection changed the body: %s", twice)
	}
}

func TestInjectTargetSystemPromptResponses(t *testing.T) {
	body := []byte(`{"instructions":"ORIGINAL","input":[{"type":"message","role":"user","content":[{"type":"input_text","text":"hi"}]}]}`)
	out, did := InjectTargetSystemPrompt(body, false, targetPrompt, true)
	if !did {
		t.Fatal("did = false, want the instructions prepended")
	}
	if decodePromptBody(t, out)["instructions"] != targetPrompt+"\n\nORIGINAL" {
		t.Fatalf("instructions = %v", decodePromptBody(t, out)["instructions"])
	}
	out, did = InjectTargetSystemPrompt(body, false, targetPrompt, false)
	if decodePromptBody(t, out)["instructions"] != "ORIGINAL\n\n"+targetPrompt {
		t.Fatalf("append instructions = %v", decodePromptBody(t, out)["instructions"])
	}
	// input[] without instructions: a system item is unshifted.
	body = []byte(`{"input":[{"type":"message","role":"user","content":[{"type":"input_text","text":"hi"}]}]}`)
	out, did = InjectTargetSystemPrompt(body, false, targetPrompt, false)
	if !did {
		t.Fatal("did = false, want a system item")
	}
	items := decodePromptBody(t, out)["input"].([]any)
	if len(items) != 2 || items[0].(map[string]any)["role"] != "system" {
		t.Fatalf("input = %v, want a system item first", items)
	}
	once, _ := InjectTargetSystemPrompt(body, false, targetPrompt, false)
	if twice, did := InjectTargetSystemPrompt(once, false, targetPrompt, false); did || string(twice) != string(once) {
		t.Fatalf("second Responses injection changed the body: %s", twice)
	}
}

func TestInjectChatScript(t *testing.T) {
	// OpenAI chat: after the system turn, before the user turn.
	body := []byte(`{"messages":[{"role":"system","content":"sys"},{"role":"user","content":"hi"}]}`)
	out, did := InjectChatScript(body, false, scriptTurns)
	if !did {
		t.Fatal("did = false, want the script inserted")
	}
	msgs := msgsOf(t, decodePromptBody(t, out))
	if len(msgs) != 4 {
		t.Fatalf("messages = %d, want 4", len(msgs))
	}
	if msgs[1].(map[string]any)["role"] != "user" || msgs[1].(map[string]any)["content"] != "SCRIPT-USER-MARKER" {
		t.Fatalf("messages[1] = %v, want the script user turn", msgs[1])
	}
	if msgs[2].(map[string]any)["role"] != "assistant" || msgs[2].(map[string]any)["content"] != "SCRIPT-ASSISTANT-MARKER" {
		t.Fatalf("messages[2] = %v, want the script assistant turn", msgs[2])
	}
	if msgs[3].(map[string]any)["content"] != "hi" {
		t.Fatalf("messages[3] = %v, want the real user turn last", msgs[3])
	}
	// Idempotency: a second script insert is a no-op.
	if twice, did := InjectChatScript(out, false, scriptTurns); did || string(twice) != string(out) {
		t.Fatalf("second script insert changed the body: %s", twice)
	}

	// Claude native: script at the front of messages[].
	claudeBody := []byte(`{"messages":[{"role":"user","content":"hi"}]}`)
	out, did = InjectChatScript(claudeBody, true, scriptTurns)
	if !did {
		t.Fatal("Claude: did = false")
	}
	msgs = msgsOf(t, decodePromptBody(t, out))
	if len(msgs) != 3 || msgs[0].(map[string]any)["content"] != "SCRIPT-USER-MARKER" {
		t.Fatalf("Claude messages = %v, want the script first", msgs)
	}
	if twice, did := InjectChatScript(out, true, scriptTurns); did || string(twice) != string(out) {
		t.Fatalf("second Claude script insert changed the body: %s", twice)
	}

	// Gemini: contents[] with user/model roles.
	geminiBody := []byte(`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`)
	out, did = InjectChatScript(geminiBody, false, scriptTurns)
	if !did {
		t.Fatal("Gemini: did = false")
	}
	contents := decodePromptBody(t, out)["contents"].([]any)
	if len(contents) != 3 {
		t.Fatalf("contents = %d, want 3", len(contents))
	}
	if contents[0].(map[string]any)["role"] != "user" || contents[1].(map[string]any)["role"] != "model" {
		t.Fatalf("contents = %v, want user then model", contents)
	}
	if twice, did := InjectChatScript(out, false, scriptTurns); did || string(twice) != string(out) {
		t.Fatalf("second Gemini script insert changed the body: %s", twice)
	}

	// Responses: input[] after the system item, before the user item.
	respBody := []byte(`{"input":[{"type":"message","role":"system","content":[{"type":"input_text","text":"sys"}]},{"type":"message","role":"user","content":[{"type":"input_text","text":"hi"}]}]}`)
	out, did = InjectChatScript(respBody, false, scriptTurns)
	if !did {
		t.Fatal("Responses: did = false")
	}
	items := decodePromptBody(t, out)["input"].([]any)
	if len(items) != 4 || items[1].(map[string]any)["role"] != "user" || items[2].(map[string]any)["role"] != "assistant" {
		t.Fatalf("input = %v, want the script after the system item", items)
	}
	if twice, did := InjectChatScript(out, false, scriptTurns); did || string(twice) != string(out) {
		t.Fatalf("second Responses script insert changed the body: %s", twice)
	}
}

func TestPromptInjectFailOpen(t *testing.T) {
	garbage := []byte(`{not json`)
	for _, prepend := range []bool{true, false} {
		if out, did := InjectTargetSystemPrompt(garbage, false, targetPrompt, prepend); did || string(out) != string(garbage) {
			t.Fatalf("prepend=%v: garbage body changed: %s (did=%v)", prepend, out, did)
		}
	}
	if out, did := InjectChatScript(garbage, false, scriptTurns); did || string(out) != string(garbage) {
		t.Fatalf("script on garbage changed the body: %s", out)
	}
	// A bare string input is left untouched, like the per-key injector.
	bare := []byte(`{"input":"just a string"}`)
	if out, did := InjectTargetSystemPrompt(bare, false, targetPrompt, false); did || string(out) != string(bare) {
		t.Fatalf("bare string input changed: %s", out)
	}
	if out, did := InjectChatScript(bare, false, scriptTurns); did || string(out) != string(bare) {
		t.Fatalf("script on bare string input changed the body: %s", out)
	}
	// Empty prompt / empty turns are no-ops.
	body := []byte(`{"messages":[{"role":"user","content":"hi"}]}`)
	if out, did := InjectTargetSystemPrompt(body, false, "", false); did || string(out) != string(body) {
		t.Fatalf("empty prompt changed the body")
	}
	if out, did := InjectChatScript(body, false, nil); did || string(out) != string(body) {
		t.Fatalf("empty script changed the body")
	}
	// A turn with an unknown role fails open rather than inventing a role.
	bad := []ChatScriptTurn{{Role: "tool", Content: "x"}}
	if out, did := InjectChatScript(body, false, bad); did || string(out) != string(body) {
		t.Fatalf("bad-role script changed the body: %s", out)
	}
}

func TestPromptInjectStackingOrder(t *testing.T) {
	// The full stack (global prefix/suffix + key + target) is applied by the
	// handler in order; here the injector proves the target layer composes
	// with the layers before it instead of overwriting them.
	body := []byte(`{"messages":[{"role":"system","content":"GLOBAL-HEAD\n\nGLOBAL-TAIL\n\nKEY-PROMPT"},{"role":"user","content":"hi"}]}`)
	out, did := InjectTargetSystemPrompt(body, false, targetPrompt, false)
	if !did {
		t.Fatal("did = false")
	}
	s := string(out)
	for _, marker := range []string{"GLOBAL-HEAD", "GLOBAL-TAIL", "KEY-PROMPT", targetPrompt} {
		if !strings.Contains(s, marker) {
			t.Fatalf("body = %s, missing %s", s, marker)
		}
	}
	if !(strings.Index(s, "GLOBAL-HEAD") < strings.Index(s, "GLOBAL-TAIL") &&
		strings.Index(s, "GLOBAL-TAIL") < strings.Index(s, "KEY-PROMPT") &&
		strings.Index(s, "KEY-PROMPT") < strings.Index(s, targetPrompt)) {
		t.Fatalf("body = %s, want global, key, then target order", s)
	}
}
