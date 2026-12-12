// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"context"
	"strings"
	"testing"

	json "encoding/json/v2"
)

// Batch 8 backup coverage: all kv scopes + plans/teams/billing + logs
// round-trip; autoBackup credentials are redacted; an old backup without
// the new sections leaves live rows untouched.
func TestBackupExtraRoundTrip(t *testing.T) {
	repo, cleanup := setupSettingsTestDB(t)
	defer cleanup()
	h := &DashboardHandler{Repo: repo}
	raw := repo.RawDB()
	stmts := []string{
		`INSERT INTO kv(scope, key, value) VALUES('disabledModels', 'openai', '["gpt-x"]')`,
		`INSERT INTO kv(scope, key, value) VALUES('autoBackup', 'config', '{"enabled":true,"remote":{"kind":"telegram","telegramToken":"SECRET-TOKEN","telegramChat":"1"}}')`,
		`INSERT INTO teams(id, name, status, max_budget_usd, budget_duration, created_at, updated_at)
		 VALUES('grp','Group','active',10,'30d','2026-12-01T00:00:00Z','2026-12-01T00:00:00Z')`,
		`INSERT INTO auditLog(timestamp, actor, action) VALUES('2026-12-01T00:00:00Z','op','login')`,
	}
	for _, stmt := range stmts {
		if _, err := raw.Exec(stmt); err != nil {
			t.Fatalf("seed %q: %v", stmt, err)
		}
	}
	exported, err := h.exportDatabase(context.Background())
	if err != nil {
		t.Fatalf("exportDatabase: %v", err)
	}
	if exported.KV["disabledModels"]["openai"] == nil {
		t.Errorf("kv disabledModels missing from export: %v", exported.KV)
	}
	if len(exported.Teams) != 1 {
		t.Errorf("teams = %v, want 1 row", exported.Teams)
	}
	if len(exported.Logs["auditLog"]) != 1 {
		t.Errorf("logs auditLog = %v, want 1 row", exported.Logs)
	}
	blob, _ := json.Marshal(exported)
	if strings.Contains(string(blob), "SECRET-TOKEN") {
		t.Error("autoBackup telegram token leaked into backup")
	}

	// Wipe the seeded rows, restore from the export payload.
	for _, stmt := range []string{`DELETE FROM kv`, `DELETE FROM teams`, `DELETE FROM auditLog`} {
		if _, err := raw.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	var payload map[string]any
	if err := json.Unmarshal(blob, &payload); err != nil {
		t.Fatal(err)
	}
	if _, err := h.importDatabase(context.Background(), payload, false); err != nil {
		t.Fatalf("importDatabase: %v", err)
	}
	var n int
	if err := raw.QueryRow(`SELECT COUNT(*) FROM kv WHERE scope='disabledModels'`).Scan(&n); err != nil || n != 1 {
		t.Errorf("restored disabledModels rows = %d err=%v, want 1", n, err)
	}
	if err := raw.QueryRow(`SELECT COUNT(*) FROM teams WHERE id='grp'`).Scan(&n); err != nil || n != 1 {
		t.Errorf("restored teams = %d err=%v, want 1", n, err)
	}
	if err := raw.QueryRow(`SELECT COUNT(*) FROM auditLog`).Scan(&n); err != nil || n != 1 {
		t.Errorf("restored auditLog = %d err=%v, want 1", n, err)
	}

	// Old-format backup (no kv/teams/logs sections) must not wipe them.
	old := map[string]any{
		"providerConnections": []any{}, "providerNodes": []any{},
		"proxyPools": []any{}, "apiKeys": []any{}, "combos": []any{},
	}
	if _, err := h.importDatabase(context.Background(), old, false); err != nil {
		t.Fatalf("old import: %v", err)
	}
	if err := raw.QueryRow(`SELECT COUNT(*) FROM teams WHERE id='grp'`).Scan(&n); err != nil || n != 1 {
		t.Errorf("old backup wiped teams: %d err=%v, want 1", n, err)
	}
	if err := raw.QueryRow(`SELECT COUNT(*) FROM kv WHERE scope='disabledModels'`).Scan(&n); err != nil || n != 1 {
		t.Errorf("old backup wiped kv scope: %d err=%v, want 1", n, err)
	}
}
