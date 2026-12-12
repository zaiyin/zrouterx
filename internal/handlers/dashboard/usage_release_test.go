// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import "testing"

// Capacity means at least one measured window and none exhausted; anything
// weaker must not unlock a 429 account.
func TestUsageHasQuotaCapacity(t *testing.T) {
	cases := []struct {
		name   string
		quotas map[string]any
		want   bool
	}{
		{"empty", map[string]any{}, false},
		{"remaining pct", map[string]any{"a": map[string]any{"remainingPercentage": 40.0}}, true},
		{"exhausted pct", map[string]any{"a": map[string]any{"remainingPercentage": 0.0}}, false},
		{"one of two exhausted", map[string]any{
			"a": map[string]any{"remainingPercentage": 40.0},
			"b": map[string]any{"remainingPercentage": 0.0},
		}, false},
		{"used total", map[string]any{"a": map[string]any{"used": 10.0, "total": 100.0}}, true},
		{"used up", map[string]any{"a": map[string]any{"used": 100.0, "total": 100.0}}, false},
		{"unlimited only", map[string]any{"a": map[string]any{"unlimited": true}}, false},
		{"unmeasured", map[string]any{"a": map[string]any{"displayName": "x"}}, false},
	}
	for _, tc := range cases {
		if got := usageHasQuotaCapacity(tc.quotas); got != tc.want {
			t.Errorf("%s: usageHasQuotaCapacity = %v, want %v", tc.name, got, tc.want)
		}
	}
}
