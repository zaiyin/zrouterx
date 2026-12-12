// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package tokensaver

import (
	"strings"

	json "encoding/json/v2"
)

// Session paragraph dedup (thunderkex concept, batch 8): agent sessions
// re-send the same large paragraph turn after turn (a pasted file, a system
// reminder, a tool result echoed back). When the operator arms it, a
// paragraph that already appeared earlier in the SAME request collapses to
// a short marker, so the model pays for it once.
//
// Safety rails, because this rewrites user content:
//   - Opt-in only (settings paragraphDedupEnabled, default OFF).
//   - System messages are never rewritten and never seed the seen set:
//     system prompt semantics stay byte-identical.
//   - Tool-call / tool-result messages are never rewritten: a tool result
//     is evidence, and deduping it against prose would break the
//     tool-call pair contract.
//   - Only paragraphs of at least MinDedupParagraphChars collapse; short
//     repeated lines ("yes", headings, list items) are meaning, not waste.
//   - The first occurrence always stays verbatim.

// MinDedupParagraphChars is the smallest paragraph worth collapsing.
const MinDedupParagraphChars = 200

const dedupMarker = "[repeated paragraph removed by Token Saver]"

// DedupParagraphs collapses repeated paragraphs across the request's
// messages. It returns the rewritten body, whether it changed, and the
// estimated tokens saved (chars/4, the estimator the RTK path reports).
func DedupParagraphs(body []byte) ([]byte, bool, int) {
	var req map[string]any
	if err := json.Unmarshal(body, &req); err != nil {
		return body, false, 0
	}
	msgs, ok := req["messages"].([]any)
	if !ok {
		// Responses shape.
		msgs, ok = req["input"].([]any)
		if !ok {
			return body, false, 0
		}
	}
	seen := map[string]bool{}
	savedChars := 0
	changed := false
	for _, item := range msgs {
		msg, ok := item.(map[string]any)
		if !ok || dedupProtectedMessage(msg) {
			continue
		}
		switch content := msg["content"].(type) {
		case string:
			next, saved := dedupText(content, seen)
			if saved > 0 {
				msg["content"] = next
				savedChars += saved
				changed = true
			}
		case []any:
			for _, block := range content {
				bm, ok := block.(map[string]any)
				if !ok {
					continue
				}
				if t, _ := bm["type"].(string); t != "text" && t != "input_text" {
					continue
				}
				text, _ := bm["text"].(string)
				if text == "" {
					continue
				}
				next, saved := dedupText(text, seen)
				if saved > 0 {
					bm["text"] = next
					savedChars += saved
					changed = true
				}
			}
		}
	}
	if !changed {
		return body, false, 0
	}
	out, err := json.Marshal(req)
	if err != nil {
		return body, false, 0
	}
	return out, true, savedChars / 4
}

// dedupProtectedMessage reports whether a message must stay verbatim:
// system/developer prompts and anything carrying tool calls or results.
func dedupProtectedMessage(msg map[string]any) bool {
	role, _ := msg["role"].(string)
	switch strings.ToLower(role) {
	case "system", "developer", "tool", "function":
		return true
	}
	if _, ok := msg["tool_calls"]; ok {
		return true
	}
	if _, ok := msg["tool_call_id"]; ok {
		return true
	}
	if t, _ := msg["type"].(string); strings.Contains(t, "tool") || strings.Contains(t, "function_call") {
		return true
	}
	return false
}

// dedupText collapses repeated paragraphs in one text, seeding and reading
// the shared seen set. Paragraphs split on blank lines.
func dedupText(text string, seen map[string]bool) (string, int) {
	paras := strings.Split(text, "\n\n")
	saved := 0
	for i, para := range paras {
		key := strings.TrimSpace(para)
		if len(key) < MinDedupParagraphChars {
			continue
		}
		if seen[key] {
			saved += len(para) - len(dedupMarker)
			paras[i] = dedupMarker
			continue
		}
		seen[key] = true
	}
	if saved <= 0 {
		return text, 0
	}
	return strings.Join(paras, "\n\n"), saved
}
