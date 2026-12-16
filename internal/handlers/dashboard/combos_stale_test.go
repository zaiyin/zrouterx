// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"bytes"
	json "encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

// Deleting one custom model prunes it from manual combos and pins in the
// same request and reports the cascade, including a combo it emptied.
func TestHandleDeleteCustomModel_CascadesIntoCombos(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	if err := repo.SetKV("customModels", "nara|old-model|llm",
		`{"id":"old-model","providerAlias":"nara","type":"llm"}`); err != nil {
		t.Fatalf("seed model: %v", err)
	}
	seed := func(id, name, models string) {
		t.Helper()
		if _, err := repo.RawDB().Exec(
			`INSERT INTO combos (id, name, models, createdAt, updatedAt) VALUES (?, ?, ?, 'v0', 'v0')`,
			id, name, models); err != nil {
			t.Fatalf("seed combo %s: %v", name, err)
		}
	}
	seed("c1", "main", `["nara/old-model","oc/keep-me"]`)
	seed("c2", "solo", `["nara/old-model"]`)
	if _, err := repo.RawDB().Exec(
		`INSERT INTO settings (id, data) VALUES (1, ?)`,
		`{"comboStrategies":{"main":{"audioModel":"nara/old-model"}}}`); err != nil {
		t.Fatalf("seed settings: %v", err)
	}

	h := NewDashboardHandler(repo)
	router := chi.NewRouter()
	RegisterRoutes(router, h)
	req := httptest.NewRequest(http.MethodDelete, "/api/models/custom/nara%7Cold-model%7Cllm", bytes.NewReader(nil))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		ComboSync struct {
			CombosUpdated  int      `json:"combosUpdated"`
			MembersRemoved int      `json:"membersRemoved"`
			PinsCleared    int      `json:"pinsCleared"`
			EmptiedCombos  []string `json:"emptiedCombos"`
		} `json:"comboSync"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	sync := resp.ComboSync
	if sync.CombosUpdated != 2 || sync.MembersRemoved != 2 || sync.PinsCleared != 1 ||
		len(sync.EmptiedCombos) != 1 || sync.EmptiedCombos[0] != "solo" {
		t.Errorf("comboSync = %+v, want 2/2/1 emptied [solo]", sync)
	}
	main, _ := repo.GetComboByName("main")
	if main == nil || main.Models != `["oc/keep-me"]` {
		t.Errorf("main after cascade: %+v", main)
	}
}

// A member left behind by an earlier delete (or a provider catalog update)
// is derived as stale on the combo list, and clean-stale removes it plus a
// stale pin without touching live members or bare names.
func TestStaleMembers_DetectedAndCleaned(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	// One live custom model under a node prefix; "nara/gone" was deleted
	// before the cascade existed. "oc/keep-me" is a registry spelling the
	// universe may or may not list, so the live member uses the custom row.
	if err := repo.SetKV("customModels", "nara|live-model|llm",
		`{"id":"live-model","providerAlias":"nara","type":"llm"}`); err != nil {
		t.Fatalf("seed model: %v", err)
	}
	if _, err := repo.RawDB().Exec(
		`INSERT INTO providerNodes (id, type, name, data, createdAt, updatedAt)
		 VALUES ('node-nara', 'openai-compatible', 'Nara', '{"prefix":"nara"}', 'v0', 'v0')`); err != nil {
		t.Fatalf("seed node: %v", err)
	}
	if _, err := repo.RawDB().Exec(
		`INSERT INTO combos (id, name, models, createdAt, updatedAt) VALUES
		 ('c1', 'main', '["nara/gone","nara/live-model","other-combo","bare-id"]', 'v0', 'v0'),
		 ('c2', 'other-combo', '["nara/live-model"]', 'v0', 'v0')`); err != nil {
		t.Fatalf("seed combos: %v", err)
	}
	if _, err := repo.RawDB().Exec(
		`INSERT INTO settings (id, data) VALUES (1, ?)`,
		`{"comboStrategies":{"main":{"visionModel":"nara/gone","audioModel":"nara/live-model"}}}`); err != nil {
		t.Fatalf("seed settings: %v", err)
	}

	h := NewDashboardHandler(repo)
	router := chi.NewRouter()
	RegisterRoutes(router, h)

	req := httptest.NewRequest(http.MethodGet, "/api/combos", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list combos: %d %s", rec.Code, rec.Body.String())
	}
	var combos []struct {
		Name             string   `json:"name"`
		StaleMembers     []string `json:"staleMembers"`
		StaleVisionModel bool     `json:"staleVisionModel"`
		StaleAudioModel  bool     `json:"staleAudioModel"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &combos); err != nil {
		t.Fatalf("unmarshal combos: %v", err)
	}
	var main *struct {
		Name             string   `json:"name"`
		StaleMembers     []string `json:"staleMembers"`
		StaleVisionModel bool     `json:"staleVisionModel"`
		StaleAudioModel  bool     `json:"staleAudioModel"`
	}
	for i := range combos {
		if combos[i].Name == "main" {
			main = &combos[i]
		}
	}
	if main == nil {
		t.Fatal("main combo missing from list")
	}
	if len(main.StaleMembers) != 1 || main.StaleMembers[0] != "nara/gone" {
		t.Errorf("staleMembers = %v, want [nara/gone] only", main.StaleMembers)
	}
	if !main.StaleVisionModel || main.StaleAudioModel {
		t.Errorf("stale pins vision=%v audio=%v, want true/false", main.StaleVisionModel, main.StaleAudioModel)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/combos/c1/clean-stale", bytes.NewReader(nil))
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("clean-stale: %d %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		RemovedMembers int  `json:"removedMembers"`
		PinsCleared    int  `json:"pinsCleared"`
		Emptied        bool `json:"emptied"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal clean: %v", err)
	}
	if resp.RemovedMembers != 1 || resp.PinsCleared != 1 || resp.Emptied {
		t.Errorf("clean resp = %+v, want 1/1/false", resp)
	}
	combo, _ := repo.GetComboByName("main")
	if combo == nil || combo.Models != `["nara/live-model","other-combo","bare-id"]` {
		t.Errorf("main after clean: %+v", combo)
	}
	settings, err := repo.GetSettings()
	if err != nil {
		t.Fatalf("settings: %v", err)
	}
	cs := settings.ComboStrategies["main"]
	if cs.VisionModel != "" || cs.AudioModel != "nara/live-model" {
		t.Errorf("pins after clean = vision %q audio %q", cs.VisionModel, cs.AudioModel)
	}
}
