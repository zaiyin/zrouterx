// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"time"

	"zrouterx/proxy/internal/log"
)

// usageHasQuotaCapacity reports whether a live usage read measured at least
// one quota window and none of them is exhausted (decolua/9router d70dace
// hasQuotaCapacity). A window counts as measured when it carries a
// remainingPercentage, or a used/total pair; unlimited windows carry no
// signal either way and are ignored.
func usageHasQuotaCapacity(quotas map[string]any) bool {
	measured := 0
	for _, raw := range quotas {
		window, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if unlimited, _ := window["unlimited"].(bool); unlimited {
			continue
		}
		remaining, ok := windowRemainingPercent(window)
		if !ok {
			continue
		}
		measured++
		if remaining <= 0 {
			return false
		}
	}
	return measured > 0
}

func windowRemainingPercent(window map[string]any) (float64, bool) {
	if pct, ok := window["remainingPercentage"].(float64); ok {
		return pct, true
	}
	total, tok := window["total"].(float64)
	used, uok := window["used"].(float64)
	if tok && uok && total > 0 {
		return (total - used) / total * 100, true
	}
	return 0, false
}

// releaseRateLimitFromUsage unlocks a 429-limited connection when the usage
// read that just completed shows quota available again — the reset or
// top-up happened outside the gateway, so the stored lock is stale
// (decolua/9router d70dace). Best-effort: a release failure never fails the
// usage response the operator asked for.
func (h *DashboardHandler) releaseRateLimitFromUsage(connID, provider string, res usageResult, readStartedAt time.Time) {
	if h.Repo == nil || res.message != "" || !usageHasQuotaCapacity(res.quotas) {
		return
	}
	released, err := h.Repo.ReleaseRateLimitLocks(connID, readStartedAt)
	if err != nil {
		log.Warn("usage", "release 429 lock failed", "provider", provider, "conn", connID, "error", err)
		return
	}
	if released {
		log.Info("usage", "quota available again, released 429 locks", "provider", provider, "conn", connID)
	}
}
