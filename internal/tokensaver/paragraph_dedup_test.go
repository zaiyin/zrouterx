// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package tokensaver

import (
	"fmt"
	"strings"
	"testing"

	json "encoding/json/v2"
)

func dedupBody(t *testing.T, msgs []map[string]any) []byte {
	t.Helper()
	b, err := json.Marshal(map[string]any{"model": "m", "messages": msgs})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestDedupParagraphsCollapsesRepeats(t *testing.T) {
	para := strings.Repeat("The quick brown fox jumps over the lazy dog. ", 8) // >200 chars
	body := dedupBody(t, []map[string]any{
		{"role": "system", "content": para},
		{"role": "user", "content": "first\n\n" + para},
		{"role": "assistant", "content": "ok"},
		{"role": "user", "content": "again\n\n" + para},
		{"role": "tool", "tool_call_id": "1", "content": para},
	})
	out, changed, saved := DedupParagraphs(body)
	if !changed || saved <= 0 {
		t.Fatalf("changed=%v saved=%d, want true/>0", changed, saved)
	}
	s := string(out)
	// System + first user + tool result keep the paragraph verbatim (3x);
	// the second user copy collapses.
	if n := strings.Count(s, "quick brown fox"); n != 8*3 {
		t.Errorf("paragraph occurrences = %d sentence copies, want %d (system+first+tool)", n, 24)
	}
	if !strings.Contains(s, dedupMarker) {
		t.Error("marker missing")
	}
	t.Logf("estimated tokens saved: %d", saved)
}

func TestDedupParagraphsLeavesShortAndUnique(t *testing.T) {
	body := dedupBody(t, []map[string]any{
		{"role": "user", "content": "yes\n\nyes\n\n" + strings.Repeat("unique ", 40)},
		{"role": "user", "content": "yes"},
	})
	if _, changed, _ := DedupParagraphs(body); changed {
		t.Error("short/unique paragraphs must not collapse")
	}
}

func TestDedupParagraphsToolCallPairUntouched(t *testing.T) {
	para := strings.Repeat("tool output line with plenty of detail here. ", 8)
	body := dedupBody(t, []map[string]any{
		{"role": "user", "content": para},
		{"role": "assistant", "content": "", "tool_calls": []any{map[string]any{"id": "1", "type": "function"}}},
		{"role": "tool", "tool_call_id": "1", "content": para},
		{"role": "user", "content": fmt.Sprintf("repeat:\n\n%s", para)},
	})
	out, changed, _ := DedupParagraphs(body)
	if !changed {
		t.Fatal("expected the repeated user paragraph to collapse")
	}
	if n := strings.Count(string(out), "tool output line"); n != 8*2 {
		t.Errorf("tool result must stay verbatim; sentence copies = %d, want 16", n)
	}
}
