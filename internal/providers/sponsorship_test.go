// 9RouterX — all source code port and modification by https://github.com/yanstd888/ — https://t.me/aiclub_id
package providers

import "testing"

// TestNoSponsorshipProviders pins the removal of the upstream Sponsorship
// placement section, including the SuperToken sponsor provider: no sponsor
// slots, no sponsorship category, no sponsor authType in the catalog.
func TestNoSponsorshipProviders(t *testing.T) {
	for _, id := range []string{"sponsor-slot-2", "sponsor-slot-3", "sponsor-slot-4", "supertoken"} {
		if _, ok := ProviderRegistry[id]; ok {
			t.Errorf("sponsor entry %q is still registered", id)
		}
		if _, ok := KnownProviders[id]; ok {
			t.Errorf("sponsor entry %q is still routable", id)
		}
	}
	for id, meta := range ProviderRegistry {
		if string(meta.Category) == "sponsorship" {
			t.Errorf("provider %q still in sponsorship category", id)
		}
		if meta.AuthType == "sponsor" {
			t.Errorf("provider %q still has sponsor authType", id)
		}
	}
}
