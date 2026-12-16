// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package db

import (
	"context"
	"testing"
)

func seedSyncCombo(t *testing.T, repo *Repo, id, name, models string) {
	t.Helper()
	if _, err := repo.db.Exec(
		`INSERT INTO combos (id, name, models, createdAt, updatedAt) VALUES (?, ?, ?, 'v0', 'v0')`,
		id, name, models,
	); err != nil {
		t.Fatalf("seed combo %s: %v", name, err)
	}
}

func seedSyncSettings(t *testing.T, repo *Repo, data string) {
	t.Helper()
	if _, err := repo.db.Exec(
		`INSERT INTO settings (id, data) VALUES (1, ?) ON CONFLICT(id) DO UPDATE SET data = excluded.data`, data,
	); err != nil {
		t.Fatalf("seed settings: %v", err)
	}
}

// Deleting a provider model cascades into combos: the member is dropped,
// vision/audio pins naming it are cleared, other members survive, and a
// combo emptied by the cascade is kept and reported, not deleted.
func TestPruneComboModelReferences_CascadeAndEmptied(t *testing.T) {
	repo := openEphemeralSchemaDB(t)
	seedSyncCombo(t, repo, "c1", "main", `["nara/old-model","oc/keep-me"]`)
	seedSyncCombo(t, repo, "c2", "solo", `["nara/old-model"]`)
	seedSyncSettings(t, repo, `{"comboStrategies":{"main":{"visionModel":"nara/old-model","audioModel":"oc/keep-me"}}}`)

	res, err := repo.PruneComboModelReferences(context.Background(), []string{"nara/old-model"}, "")
	if err != nil {
		t.Fatalf("prune: %v", err)
	}
	if res.CombosUpdated != 2 || res.MembersRemoved != 2 || res.PinsCleared != 1 {
		t.Errorf("result = %+v, want 2 combos / 2 members / 1 pin", res)
	}
	if len(res.EmptiedCombos) != 1 || res.EmptiedCombos[0] != "solo" {
		t.Errorf("emptied = %v, want [solo]", res.EmptiedCombos)
	}
	main, err := repo.GetComboByName("main")
	if err != nil || main == nil {
		t.Fatalf("get main: %v", err)
	}
	if main.Models != `["oc/keep-me"]` {
		t.Errorf("main models = %s, want only oc/keep-me", main.Models)
	}
	solo, err := repo.GetComboByName("solo")
	if err != nil || solo == nil {
		t.Fatalf("emptied combo must be kept: %v", err)
	}
	if solo.Models != `[]` {
		t.Errorf("solo models = %s, want []", solo.Models)
	}
	settings, err := repo.GetSettings()
	if err != nil {
		t.Fatalf("settings: %v", err)
	}
	cs := settings.ComboStrategies["main"]
	if cs.VisionModel != "" || cs.AudioModel != "oc/keep-me" {
		t.Errorf("pins = vision %q audio %q, want vision cleared, audio kept", cs.VisionModel, cs.AudioModel)
	}
}

// The scoped sweep (clean-stale button) touches only its own combo.
func TestPruneComboModelReferences_ScopedToOneCombo(t *testing.T) {
	repo := openEphemeralSchemaDB(t)
	seedSyncCombo(t, repo, "c1", "one", `["nara/gone","oc/keep"]`)
	seedSyncCombo(t, repo, "c2", "two", `["nara/gone"]`)

	res, err := repo.PruneComboModelReferences(context.Background(), []string{"nara/gone"}, "c1")
	if err != nil {
		t.Fatalf("prune: %v", err)
	}
	if res.CombosUpdated != 1 || res.MembersRemoved != 1 {
		t.Errorf("result = %+v, want 1 combo / 1 member", res)
	}
	two, _ := repo.GetComboByName("two")
	if two == nil || two.Models != `["nara/gone"]` {
		t.Errorf("other combo touched: %+v", two)
	}
}

// A rename moves vision/audio pins to the new address, like members.
func TestRenameCustomModelReferences_PinsFollow(t *testing.T) {
	repo := openEphemeralSchemaDB(t)
	seedSyncCombo(t, repo, "c1", "main", `["nara/old"]`)
	seedSyncSettings(t, repo, `{"comboStrategies":{"main":{"visionModel":"nara/old","audioModel":"nara/old"}}}`)

	if _, _, err := repo.RenameCustomModelReferences(context.Background(),
		map[string]string{"nara|old|llm": "nara|new|llm"}); err != nil {
		t.Fatalf("rename: %v", err)
	}
	main, _ := repo.GetComboByName("main")
	if main == nil || main.Models != `["nara/new"]` {
		t.Errorf("members after rename: %+v", main)
	}
	settings, err := repo.GetSettings()
	if err != nil {
		t.Fatalf("settings: %v", err)
	}
	cs := settings.ComboStrategies["main"]
	if cs.VisionModel != "nara/new" || cs.AudioModel != "nara/new" {
		t.Errorf("pins after rename = vision %q audio %q, want nara/new both", cs.VisionModel, cs.AudioModel)
	}
}
