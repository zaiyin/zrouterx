// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package db

import (
	"context"
	json "encoding/json/v2"
	"fmt"
	"sort"
	"time"
)

// ComboModelPruneResult summarises one cascade that removed deleted-model
// references from combos.
type ComboModelPruneResult struct {
	CombosUpdated  int      `json:"combosUpdated"`
	MembersRemoved int      `json:"membersRemoved"`
	PinsCleared    int      `json:"pinsCleared"`
	EmptiedCombos  []string `json:"emptiedCombos,omitempty"`
}

// PruneComboModelReferences removes every combo reference to the given model
// addresses ("prefix/model", or a bare alias name): members are dropped and
// vision/audio pins naming one are cleared. onlyComboID scopes the sweep to
// one combo (the stale-member cleanup button); empty means every combo.
//
// A combo left with no members is kept, never deleted: emptying is reported
// in EmptiedCombos so the caller can warn visibly instead of the combo
// silently vanishing or silently routing nowhere.
func (r *Repo) PruneComboModelReferences(ctx context.Context, addrs []string, onlyComboID string) (ComboModelPruneResult, error) {
	res := ComboModelPruneResult{EmptiedCombos: []string{}}
	gone := make(map[string]bool, len(addrs))
	for _, a := range addrs {
		if a != "" {
			gone[a] = true
		}
	}
	if len(gone) == 0 {
		return res, nil
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return res, fmt.Errorf("prune combo model references: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	query := `SELECT id, name, models FROM combos`
	var args []any
	if onlyComboID != "" {
		query += ` WHERE id = ?`
		args = append(args, onlyComboID)
	}
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return res, fmt.Errorf("prune combo model references: read combos: %w", err)
	}
	type rewrite struct{ id, models string }
	var rewrites []rewrite
	namesByID := map[string]string{}
	for rows.Next() {
		var id, name, raw string
		if err := rows.Scan(&id, &name, &raw); err != nil {
			rows.Close()
			return res, fmt.Errorf("prune combo model references: scan combo: %w", err)
		}
		namesByID[id] = name
		var members []string
		if err := json.Unmarshal([]byte(raw), &members); err != nil {
			continue
		}
		kept := members[:0:0]
		removed := 0
		for _, m := range members {
			if gone[m] {
				removed++
				continue
			}
			kept = append(kept, m)
		}
		if removed == 0 {
			continue
		}
		encoded, err := json.Marshal(kept)
		if err != nil {
			rows.Close()
			return res, fmt.Errorf("prune combo model references: encode combo %s: %w", id, err)
		}
		rewrites = append(rewrites, rewrite{id, string(encoded)})
		res.MembersRemoved += removed
		if len(kept) == 0 && len(members) > 0 {
			res.EmptiedCombos = append(res.EmptiedCombos, name)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return res, fmt.Errorf("prune combo model references: iterate combos: %w", err)
	}
	rows.Close()
	now := time.Now().UTC().Format(time.RFC3339)
	for _, rw := range rewrites {
		if _, err := tx.ExecContext(ctx,
			`UPDATE combos SET models = ?, updatedAt = ? WHERE id = ?`, rw.models, now, rw.id,
		); err != nil {
			return res, fmt.Errorf("prune combo model references: update combo %s: %w", rw.id, err)
		}
		res.CombosUpdated++
	}
	if err := tx.Commit(); err != nil {
		return res, fmt.Errorf("prune combo model references: commit: %w", err)
	}
	sort.Strings(res.EmptiedCombos)

	// Vision/audio pins live in the settings blob, keyed by combo name.
	// Clearing runs through updateSettings so it serialises with every
	// other settings writer.
	pins, err := r.rewriteComboPins(func(comboName, field, value string) (string, bool) {
		if onlyComboID != "" && namesByID[onlyComboID] != comboName {
			return value, false
		}
		if gone[value] {
			return "", true
		}
		return value, false
	})
	if err != nil {
		return res, err
	}
	res.PinsCleared = pins
	return res, nil
}

// rewriteComboPins applies fn to every visionModel/audioModel pin in the
// stored combo strategies and returns how many pins changed. fn returns the
// new value and whether it changed.
func (r *Repo) rewriteComboPins(fn func(comboName, field, value string) (string, bool)) (int, error) {
	changed := 0
	err := r.updateSettings(func(existing map[string]any) error {
		strategies, _ := existing["comboStrategies"].(map[string]any)
		for name, rawEntry := range strategies {
			entry, _ := rawEntry.(map[string]any)
			if entry == nil {
				continue
			}
			for _, field := range []string{"visionModel", "audioModel"} {
				value, _ := entry[field].(string)
				if value == "" {
					continue
				}
				if next, ok := fn(name, field, value); ok {
					if next == "" {
						delete(entry, field)
					} else {
						entry[field] = next
					}
					changed++
				}
			}
			strategies[name] = entry
		}
		if changed > 0 {
			existing["comboStrategies"] = strategies
		}
		return nil
	})
	if err != nil {
		return changed, fmt.Errorf("rewrite combo pins: %w", err)
	}
	return changed, nil
}
