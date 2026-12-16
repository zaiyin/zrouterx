// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"context"
	json "encoding/json/v2"
	"net/http"
	"strings"

	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/handlerutil"
	"zrouterx/proxy/internal/log"
	"zrouterx/proxy/internal/models"
	"zrouterx/proxy/internal/providers"
)

// Combo↔provider-model synchronisation.
//
// A combo member is a stored "prefix/model" address. When the operator
// deletes that model from its provider (the provider shipped a new catalog),
// the address used to dangle: the member stayed in the combo and every
// request that reached it failed upstream before falling through. Three
// mechanisms keep them in step now:
//
//   - Cascade: deleting a custom model (single or a whole provider's list)
//     prunes the address from every combo and clears vision/audio pins
//     naming it, in the same request, and reports what it removed.
//   - Rename: bulk-edit renames already rewrote members; pins follow too
//     (db.RenameCustomModelReferences).
//   - Stale detection: members/pins that were already dangling before the
//     cascade existed are derived on GET /api/combos and badged in the UI,
//     with POST /api/combos/{id}/clean-stale as the one-click cleanup.
//
// Detection is deliberately conservative — a member is only stale when the
// gateway can prove the model is gone:
//   - "prefix/model" where prefix resolves to a provider/node with a known
//     finite model list and model is not in it (registry/synced catalog +
//     custom rows, minus disabled), or prefix resolves to nothing at all
//     (the node was deleted).
//   - Bare names (nested combo, model alias, bare model id) and prefixes of
//     passthrough providers with no known list are never judged: the model
//     may exist upstream even though no catalog here lists it.

// modelUniverse is the set of model addresses the gateway knows exist, plus
// the prefixes it can judge membership for.
type modelUniverse struct {
	known     map[string]bool // "prefix/model" addresses that exist
	judgeable map[string]bool // prefixes with a known finite model list
	bare      map[string]bool // combo names + model alias names
}

func (u *modelUniverse) isStale(addr string) bool {
	addr = strings.TrimSpace(addr)
	if addr == "" || u.known[addr] || u.bare[addr] {
		return false
	}
	prefix, _, ok := strings.Cut(addr, "/")
	if !ok {
		return false // bare id: resolution may still find it, never judge
	}
	if u.judgeable[prefix] {
		return true
	}
	// A prefix that is neither a known provider alias/id nor a node prefix
	// names a deleted node: nothing can serve it.
	return !u.known["\x00prefix\x00"+prefix]
}

// buildModelUniverse snapshots every model address that exists: registry and
// synced catalogs for every provider (both alias and canonical spellings),
// custom-model rows (prefix and node-id spellings), minus disabled models.
func (h *DashboardHandler) buildModelUniverse(combos []*models.Combo) (*modelUniverse, error) {
	u := &modelUniverse{
		known:     map[string]bool{},
		judgeable: map[string]bool{},
		bare:      map[string]bool{},
	}
	for _, combo := range combos {
		u.bare[combo.Name] = true
	}
	if aliases, err := h.Repo.GetModelAliases(); err == nil {
		for alias := range aliases {
			u.bare[string(alias)] = true
		}
	}
	disabled, err := h.disabledModelsByAlias()
	if err != nil {
		return nil, err
	}
	nodePrefixes, err := h.Repo.GetProviderNodePrefixMap()
	if err != nil {
		return nil, err
	}
	nodeIDToPrefix := map[string]string{}
	for nodeID, prefix := range nodePrefixes {
		if prefix == "" {
			continue
		}
		nodeIDToPrefix[nodeID] = prefix
		u.known["\x00prefix\x00"+prefix] = true
		u.known["\x00prefix\x00"+nodeID] = true
	}

	for providerID := range providers.KnownProviders {
		alias := providers.GetProviderAlias(providerID)
		if alias == "" {
			alias = providerID
		}
		u.known["\x00prefix\x00"+alias] = true
		u.known["\x00prefix\x00"+providerID] = true
		list := providers.GetProviderModels(providerID)
		if len(list) == 0 {
			continue // passthrough provider: no finite list to judge against
		}
		u.judgeable[alias] = true
		u.judgeable[providerID] = true
		for _, modelID := range list {
			if _, off := disabled[alias][modelID]; off {
				continue
			}
			if _, off := disabled[providerID][modelID]; off {
				continue
			}
			u.known[alias+"/"+modelID] = true
			u.known[providerID+"/"+modelID] = true
		}
	}

	custom, err := h.Repo.GetKVScope("customModels")
	if err != nil {
		return nil, err
	}
	for key, raw := range custom {
		alias, modelID, _ := splitCustomModelKey(key)
		var entry struct {
			ProviderAlias string `json:"providerAlias"`
			ID            string `json:"id"`
		}
		if err := json.Unmarshal([]byte(raw), &entry); err == nil {
			if entry.ID != "" {
				modelID = entry.ID
			}
			if entry.ProviderAlias != "" {
				alias = entry.ProviderAlias
			}
		}
		if alias == "" || modelID == "" {
			continue
		}
		spellings := []string{alias}
		if prefix, ok := nodeIDToPrefix[alias]; ok {
			spellings = append(spellings, prefix)
		}
		for _, spelling := range spellings {
			if _, off := disabled[spelling][modelID]; off {
				// Disabled: exists but turned off. Still judgeable — the
				// member cannot serve — but only mark the prefix, never
				// add the address as known.
				u.judgeable[spelling] = true
				continue
			}
			u.known[spelling+"/"+modelID] = true
			u.judgeable[spelling] = true
		}
	}
	return u, nil
}

// annotateStaleCombos derives StaleMembers/StaleVisionModel/StaleAudioModel
// on each combo. Best-effort: a universe read failure leaves the combos
// unannotated rather than failing the list.
func (h *DashboardHandler) annotateStaleCombos(combos []*models.Combo) {
	u, err := h.buildModelUniverse(combos)
	if err != nil {
		log.Warn("combo-sync", "stale detection skipped", "error", err)
		return
	}
	settings, _ := h.Repo.GetSettings()
	for _, combo := range combos {
		members, _ := comboModels(combo.Models)
		for _, m := range members {
			if u.isStale(m) {
				combo.StaleMembers = append(combo.StaleMembers, m)
			}
		}
		if settings == nil {
			continue
		}
		if cs, ok := settings.ComboStrategies[combo.Name]; ok {
			combo.StaleVisionModel = cs.VisionModel != "" && u.isStale(cs.VisionModel)
			combo.StaleAudioModel = cs.AudioModel != "" && u.isStale(cs.AudioModel)
		}
	}
}

// HandleCleanStaleCombo handles POST /api/combos/{id}/clean-stale: removes
// the combo's stale members and clears stale vision/audio pins. The combo
// itself is kept even if it empties; the response says so.
func (h *DashboardHandler) HandleCleanStaleCombo(w http.ResponseWriter, r *http.Request) {
	id := getURLParam(r, "id")
	if id == "" {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "missing combo id")
		return
	}
	combos, err := h.Repo.GetCombos()
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var target *models.Combo
	for _, c := range combos {
		if c.ID == id {
			target = c
		}
	}
	if target == nil {
		handlerutil.WriteJSONError(w, http.StatusNotFound, "combo not found")
		return
	}
	h.annotateStaleCombos(combos)
	stale := append([]string{}, target.StaleMembers...)
	if settings, _ := h.Repo.GetSettings(); settings != nil {
		if cs, ok := settings.ComboStrategies[target.Name]; ok {
			if target.StaleVisionModel {
				stale = append(stale, cs.VisionModel)
			}
			if target.StaleAudioModel {
				stale = append(stale, cs.AudioModel)
			}
		}
	}
	res, err := h.Repo.PruneComboModelReferences(r.Context(), stale, id)
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{
		"status":         "ok",
		"combo":          target.Name,
		"removedMembers": res.MembersRemoved,
		"pinsCleared":    res.PinsCleared,
		"emptied":        len(res.EmptiedCombos) > 0,
	})
}

// cascadeDeletedModels prunes combo references to models the operator just
// deleted. Best-effort like the smart reconcile — the delete already landed —
// but the result is returned so the delete response can report it, and a
// failure is reported, never swallowed.
func (h *DashboardHandler) cascadeDeletedModels(ctx context.Context, addrs []string) (db.ComboModelPruneResult, error) {
	res, err := h.Repo.PruneComboModelReferences(ctx, addrs, "")
	if err != nil {
		log.Warn("combo-sync", "cascade after model delete failed", "error", err)
		return res, err
	}
	if res.MembersRemoved > 0 || res.PinsCleared > 0 {
		log.Info("combo-sync", "deleted-model references pruned from combos",
			"combos", res.CombosUpdated, "members", res.MembersRemoved, "pins", res.PinsCleared,
			"emptied", res.EmptiedCombos)
	}
	return res, nil
}

// customModelAddresses returns every combo-member spelling of one custom
// model row: the key's alias, the stored providerAlias, and the node display
// prefix when the alias is a node id.
func (h *DashboardHandler) customModelAddresses(key, raw string) []string {
	alias, modelID, _ := splitCustomModelKey(key)
	var entry struct {
		ProviderAlias string `json:"providerAlias"`
		ID            string `json:"id"`
	}
	if err := json.Unmarshal([]byte(raw), &entry); err == nil {
		if entry.ID != "" {
			modelID = entry.ID
		}
	}
	if modelID == "" {
		return nil
	}
	spellings := map[string]bool{}
	if alias != "" {
		spellings[alias] = true
	}
	if entry.ProviderAlias != "" {
		spellings[entry.ProviderAlias] = true
	}
	if prefixes, err := h.Repo.GetProviderNodePrefixMap(); err == nil {
		for spelling := range spellings {
			if prefix, ok := prefixes[spelling]; ok && prefix != "" {
				spellings[prefix] = true
			}
		}
	}
	out := make([]string, 0, len(spellings))
	for spelling := range spellings {
		out = append(out, spelling+"/"+modelID)
	}
	return out
}
