// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package routing

import "sort"

// LeastBusyOrder ranks combo members by ascending in-flight count (concept
// ported from luqman-v1/9router-go): the member whose provider/accounts are
// serving the fewest requests right now goes first, the rest keep stored
// order as the fallback chain. Ties keep stored order (stable), so an idle
// gateway behaves exactly like fallback.
func LeastBusyOrder(models []string, inflight []int) []string {
	type entry struct {
		model string
		busy  int
		idx   int
	}
	entries := make([]entry, len(models))
	for i, m := range models {
		busy := 0
		if i < len(inflight) && inflight[i] > 0 {
			busy = inflight[i]
		}
		entries[i] = entry{model: m, busy: busy, idx: i}
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].busy < entries[j].busy })
	out := make([]string, len(models))
	for i, e := range entries {
		out[i] = e.model
	}
	return out
}
