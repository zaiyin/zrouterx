// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package tokensaver

// promptinject.go is the per-model / per-combo prompt injector (9Router Pro
// Priority 3). It covers the two shapes one injection can take:
//
//   - a system prompt, prepended or appended to the system channel
//     (InjectTargetSystemPrompt), and
//   - a chat script, a run of user/assistant turns inserted as fake history
//     after the system prompt and before the first real user turn
//     (InjectChatScript).
//
// Wire dispatch mirrors InjectKeySystemPrompt in systeminject.go — Claude
// (labelled by the endpoint), then Kiro, Gemini (sniffed), then the OpenAI
// family (instructions string, messages[], input[], bare string input left
// untouched) — so a caller that does not know the protocol still injects into
// the right field, and the same body shape always takes the same path.
//
// Two contracts, inherited from the per-key injector. Idempotency is EXACT:
// a system prompt counts as present only as a whole string or one full
// blank-line-delimited segment (hasPromptSegment), and a script counts as
// present only when its whole turn sequence already sits at the insertion
// point — so a retried injection, or a fallback attempt that re-injects the
// same body, is a no-op and never duplicates. And everything fails open: an
// unparseable body, an unexpected field shape, or an unsupported wire (Kiro
// scripts) returns the body untouched rather than failing the request.

// ChatScriptTurn is one fake-history turn of a chat-script injection.
type ChatScriptTurn struct {
	Role    string
	Content string
}

// InjectTargetSystemPrompt injects one target system prompt into a client
// body. prepend puts it before the existing system text, append after it
// (the append path is exactly InjectKeySystemPrompt). The returned bool
// reports that the body changed; (body, false) means untouched — including
// every failure.
func InjectTargetSystemPrompt(body []byte, claudeNative bool, prompt string, prepend bool) ([]byte, bool) {
	if len(body) == 0 || prompt == "" {
		return body, false
	}
	if !prepend {
		return InjectKeySystemPrompt(body, claudeNative, prompt)
	}
	var req map[string]any
	if err := unmarshalNumbered(body, &req); err != nil {
		return body, false
	}
	if req == nil {
		return body, false
	}
	switch {
	case claudeNative:
		if out, did := injectTargetClaudeSystem(req, prompt); did {
			return out, true
		}
		return body, false
	case isKiroRequestBody(req):
		if out, did := injectTargetKiroSystem(req, prompt); did {
			return out, true
		}
		return body, false
	}
	if _, ok := req["systemInstruction"]; ok {
		if out, did := injectTargetGemini(req, prompt); did {
			return out, true
		}
		return body, false
	}
	if _, ok := req["system_instruction"]; ok {
		if out, did := injectTargetGemini(req, prompt); did {
			return out, true
		}
		return body, false
	}
	if _, ok := req["contents"]; ok {
		if out, did := injectTargetGemini(req, prompt); did {
			return out, true
		}
		return body, false
	}
	if inner, ok := req["request"].(map[string]any); ok {
		if _, ok := inner["contents"]; ok {
			if out, did := injectTargetGemini(req, prompt); did {
				return out, true
			}
			return body, false
		}
		if _, ok := inner["systemInstruction"]; ok {
			if out, did := injectTargetGemini(req, prompt); did {
				return out, true
			}
			return body, false
		}
		if _, ok := inner["system_instruction"]; ok {
			if out, did := injectTargetGemini(req, prompt); did {
				return out, true
			}
			return body, false
		}
	}
	if s, ok := req["instructions"].(string); ok {
		if out, did := injectTargetInstructionsSystem(req, s, prompt); did {
			return out, true
		}
		return body, false
	}
	if arr := anyToArray(req["messages"]); arr != nil {
		if out, did := injectTargetChatSystem(req, arr, prompt); did {
			return out, true
		}
		return body, false
	}
	if arr := anyToArray(req["input"]); arr != nil {
		if out, did := injectTargetResponsesSystem(req, arr, prompt); did {
			return out, true
		}
		return body, false
	}
	if _, ok := req["input"].(string); ok {
		return body, false
	}
	return body, false
}

// dedupSegmentPrepend puts the prompt before the current text unless it is
// already there as its own segment.
func dedupSegmentPrepend(curr, prompt string) string {
	if curr == "" {
		return prompt
	}
	if hasPromptSegment(curr, prompt) {
		return curr
	}
	return prompt + keyPromptSEP + curr
}

func injectTargetClaudeSystem(req map[string]any, prompt string) ([]byte, bool) {
	switch sys := req["system"].(type) {
	case string:
		next := dedupSegmentPrepend(sys, prompt)
		if next == sys {
			return nil, false
		}
		req["system"] = next
	case []any:
		if keyBlocksCarryText(sys, prompt) {
			return nil, false
		}
		req["system"] = append([]any{map[string]any{"type": "text", "text": prompt}}, sys...)
	case nil:
		req["system"] = prompt
	default:
		return nil, false
	}
	return remarshal(req)
}

func injectTargetGemini(req map[string]any, prompt string) ([]byte, bool) {
	target := req
	if inner, ok := req["request"].(map[string]any); ok {
		target = inner
	}
	key := "systemInstruction"
	if _, ok := target["system_instruction"]; ok {
		key = "system_instruction"
	}
	existing, _ := target[key].(map[string]any)
	if parts := anyToArray(existing["parts"]); parts != nil {
		if keyPartsCarryText(parts, prompt) {
			return nil, false
		}
		target[key] = map[string]any{"parts": append(
			[]any{map[string]any{"text": prompt}}, parts...)}
		return remarshal(req)
	}
	target[key] = map[string]any{"parts": []any{map[string]any{"text": prompt}}}
	return remarshal(req)
}

func injectTargetInstructionsSystem(req map[string]any, curr, prompt string) ([]byte, bool) {
	next := dedupSegmentPrepend(curr, prompt)
	if next == curr {
		return nil, false
	}
	req["instructions"] = next
	return remarshal(req)
}

func injectTargetChatSystem(req map[string]any, arr []any, prompt string) ([]byte, bool) {
	if keyMessagesCarryPrompt(arr, prompt) {
		return nil, false
	}
	for _, m := range arr {
		msg, ok := m.(map[string]any)
		if !ok {
			continue
		}
		role, _ := msg["role"].(string)
		if role != "system" && role != "developer" {
			continue
		}
		if content, ok := msg["content"].(string); ok {
			next := dedupSegmentPrepend(content, prompt)
			if next == content {
				return nil, false
			}
			msg["content"] = next
			return remarshal(req)
		}
		// A block-array system turn keeps its blocks: the prompt becomes a
		// new system turn ahead of it rather than rewriting the array.
		break
	}
	req["messages"] = append([]any{map[string]any{"role": "system", "content": prompt}}, arr...)
	return remarshal(req)
}

func injectTargetResponsesSystem(req map[string]any, arr []any, prompt string) ([]byte, bool) {
	if keyResponsesInputCarryPrompt(arr, prompt) {
		return nil, false
	}
	for _, item := range arr {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		typ, _ := m["type"].(string)
		role, _ := m["role"].(string)
		if typ != "message" || (role != "system" && role != "developer") {
			continue
		}
		if content, ok := m["content"].(string); ok {
			next := dedupSegmentPrepend(content, prompt)
			if next == content {
				return nil, false
			}
			m["content"] = next
			return remarshal(req)
		}
		break
	}
	req["input"] = append([]any{map[string]any{
		"type": "message", "role": "system",
		"content": []any{map[string]any{"type": "input_text", "text": prompt}},
	}}, arr...)
	return remarshal(req)
}

func injectTargetKiroSystem(req map[string]any, prompt string) ([]byte, bool) {
	cs, _ := req["conversationState"].(map[string]any)
	if cs == nil {
		return nil, false
	}
	var targetMsg map[string]any
	for _, item := range anyToArray(cs["history"]) {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if um, ok := m["userInputMessage"].(map[string]any); ok {
			targetMsg = um
			break
		}
	}
	if targetMsg == nil {
		if cur, ok := cs["currentMessage"].(map[string]any); ok {
			targetMsg, _ = cur["userInputMessage"].(map[string]any)
		}
	}
	if targetMsg == nil {
		return nil, false
	}
	content, _ := targetMsg["content"].(string)
	next := dedupSegmentPrepend(content, prompt)
	if next == content {
		return nil, false
	}
	targetMsg["content"] = next
	return remarshal(req)
}

// ---- Chat script ----

// InjectChatScript inserts turns as fake history after the system prompt and
// before the first real user turn. Roles: "user" and "assistant" (a "model"
// role is normalized to "assistant" by the caller). Empty turns, an
// unparseable body, or a wire with no turn array (Kiro, bare string input)
// leave the body untouched.
func InjectChatScript(body []byte, claudeNative bool, turns []ChatScriptTurn) ([]byte, bool) {
	if len(body) == 0 || len(turns) == 0 {
		return body, false
	}
	for _, t := range turns {
		if t.Content == "" || (t.Role != "user" && t.Role != "assistant") {
			return body, false
		}
	}
	var req map[string]any
	if err := unmarshalNumbered(body, &req); err != nil {
		return body, false
	}
	if req == nil {
		return body, false
	}
	switch {
	case claudeNative:
		if out, did := injectScriptClaude(req, turns); did {
			return out, true
		}
		return body, false
	case isKiroRequestBody(req):
		// Kiro has no turn array a script can join: fail open.
		return body, false
	}
	gemini := func() ([]byte, bool) {
		if out, did := injectScriptGemini(req, turns); did {
			return out, true
		}
		return body, false
	}
	if _, ok := req["systemInstruction"]; ok {
		return gemini()
	}
	if _, ok := req["system_instruction"]; ok {
		return gemini()
	}
	if _, ok := req["contents"]; ok {
		return gemini()
	}
	if inner, ok := req["request"].(map[string]any); ok {
		if _, ok := inner["contents"]; ok {
			return gemini()
		}
		if _, ok := inner["systemInstruction"]; ok {
			return gemini()
		}
		if _, ok := inner["system_instruction"]; ok {
			return gemini()
		}
	}
	if _, ok := req["instructions"].(string); ok {
		if out, did := injectScriptResponses(req, turns); did {
			return out, true
		}
		return body, false
	}
	if arr := anyToArray(req["input"]); arr != nil {
		if out, did := injectScriptResponses(req, turns); did {
			return out, true
		}
		return body, false
	}
	if arr := anyToArray(req["messages"]); arr != nil {
		if out, did := injectScriptChat(req, arr, turns); did {
			return out, true
		}
		return body, false
	}
	return body, false
}

// scriptInsertIndex returns where fake history goes in a turn array: after
// the leading system/developer turns, before the first real turn.
func scriptInsertIndex(arr []any) int {
	for i, m := range arr {
		msg, ok := m.(map[string]any)
		if !ok {
			return i
		}
		role, _ := msg["role"].(string)
		if role != "system" && role != "developer" {
			return i
		}
	}
	return len(arr)
}

// turnText reads a turn's text: a plain string, or the first text block of a
// block-array content. "" when the turn carries no text at all.
func turnText(m map[string]any) string {
	switch c := m["content"].(type) {
	case string:
		return c
	case []any:
		for _, b := range c {
			if bm, ok := b.(map[string]any); ok {
				if t, ok := bm["text"].(string); ok {
					return t
				}
			}
		}
	}
	return ""
}

// scriptSequencePresent reports whether turns already sit, in order, at idx
// in arr — the exact-sequence idempotency check. roleOf maps a wire role to
// the script role ("model" counts as "assistant" on the Gemini wire).
func scriptSequencePresent(arr []any, idx int, turns []ChatScriptTurn, roleOf func(string) string) bool {
	if idx+len(turns) > len(arr) {
		return false
	}
	for j, t := range turns {
		m, ok := arr[idx+j].(map[string]any)
		if !ok {
			return false
		}
		role, _ := m["role"].(string)
		if roleOf(role) != t.Role {
			return false
		}
		if turnText(m) != t.Content {
			return false
		}
	}
	return true
}

func spliceTurns(arr []any, idx int, items []any) []any {
	out := make([]any, 0, len(arr)+len(items))
	out = append(out, arr[:idx]...)
	out = append(out, items...)
	out = append(out, arr[idx:]...)
	return out
}

func injectScriptChat(req map[string]any, arr []any, turns []ChatScriptTurn) ([]byte, bool) {
	idx := scriptInsertIndex(arr)
	if scriptSequencePresent(arr, idx, turns, func(r string) string { return r }) {
		return nil, false
	}
	items := make([]any, 0, len(turns))
	for _, t := range turns {
		items = append(items, map[string]any{"role": t.Role, "content": t.Content})
	}
	req["messages"] = spliceTurns(arr, idx, items)
	return remarshal(req)
}

func injectScriptClaude(req map[string]any, turns []ChatScriptTurn) ([]byte, bool) {
	arr := anyToArray(req["messages"])
	if arr == nil {
		return nil, false
	}
	// Claude messages[] holds no system turns; the script goes at the front,
	// before the first real user turn.
	if scriptSequencePresent(arr, 0, turns, func(r string) string { return r }) {
		return nil, false
	}
	items := make([]any, 0, len(turns))
	for _, t := range turns {
		items = append(items, map[string]any{"role": t.Role, "content": t.Content})
	}
	req["messages"] = spliceTurns(arr, 0, items)
	return remarshal(req)
}

func injectScriptGemini(req map[string]any, turns []ChatScriptTurn) ([]byte, bool) {
	target := req
	if inner, ok := req["request"].(map[string]any); ok {
		target = inner
	}
	arr := anyToArray(target["contents"])
	if arr == nil {
		return nil, false
	}
	// Gemini contents[] carries no system turn, so the script goes at the
	// front; the idempotency check is parts-aware (parts[0].text), because
	// turnText reads a "content" field these turns do not carry.
	if geminiSequencePresent(arr, turns) {
		return nil, false
	}
	items := make([]any, 0, len(turns))
	for _, t := range turns {
		role := "user"
		if t.Role == "assistant" {
			role = "model"
		}
		items = append(items, map[string]any{
			"role":  role,
			"parts": []any{map[string]any{"text": t.Content}},
		})
	}
	target["contents"] = spliceTurns(arr, 0, items)
	return remarshal(req)
}

// geminiSequencePresent is the parts-aware version of scriptSequencePresent
// for Gemini contents[] turns, whose text lives in parts[0].text.
func geminiSequencePresent(arr []any, turns []ChatScriptTurn) bool {
	if len(turns) > len(arr) {
		return false
	}
	for j, t := range turns {
		m, ok := arr[j].(map[string]any)
		if !ok {
			return false
		}
		role, _ := m["role"].(string)
		want := "user"
		if t.Role == "assistant" {
			want = "model"
		}
		if role != want {
			return false
		}
		parts := anyToArray(m["parts"])
		if len(parts) == 0 {
			return false
		}
		pm, ok := parts[0].(map[string]any)
		if !ok {
			return false
		}
		text, _ := pm["text"].(string)
		if text != t.Content {
			return false
		}
	}
	return true
}

func injectScriptResponses(req map[string]any, turns []ChatScriptTurn) ([]byte, bool) {
	arr := anyToArray(req["input"])
	if arr == nil {
		return nil, false
	}
	// Insertion goes after the leading system/developer message items.
	idx := 0
	for i, item := range arr {
		m, ok := item.(map[string]any)
		if !ok {
			idx = i
			break
		}
		typ, _ := m["type"].(string)
		role, _ := m["role"].(string)
		if typ == "message" && (role == "system" || role == "developer") {
			idx = i + 1
			continue
		}
		idx = i
		break
	}
	if responsesSequencePresent(arr, idx, turns) {
		return nil, false
	}
	items := make([]any, 0, len(turns))
	for _, t := range turns {
		items = append(items, map[string]any{
			"type":    "message",
			"role":    t.Role,
			"content": []any{map[string]any{"type": "input_text", "text": t.Content}},
		})
	}
	req["input"] = spliceTurns(arr, idx, items)
	return remarshal(req)
}

// responsesSequencePresent checks the script sequence at idx in a Responses
// input[] array, reading input_text blocks.
func responsesSequencePresent(arr []any, idx int, turns []ChatScriptTurn) bool {
	if idx+len(turns) > len(arr) {
		return false
	}
	for j, t := range turns {
		m, ok := arr[idx+j].(map[string]any)
		if !ok {
			return false
		}
		typ, _ := m["type"].(string)
		role, _ := m["role"].(string)
		if typ != "message" || role != t.Role {
			return false
		}
		if turnText(m) != t.Content {
			return false
		}
	}
	return true
}
