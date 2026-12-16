// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package db

import (
	"testing"
	"time"
)

func TestClientUsageTracking(t *testing.T) {
	sqlDB, cleanup := setupTestDB(t)
	defer cleanup()
	repo := NewRepo(sqlDB)
	if err := EnsureCoreSchema(sqlDB); err != nil {
		t.Fatalf("EnsureCoreSchema: %v", err)
	}
	insert := func(provider, model, clientKey, ip, name string, prompt, completion int) {
		t.Helper()
		if err := repo.InsertUsageHistory(provider, model, "conn1", "****1234", "/v1/chat/completions",
			prompt, completion, 0, "success", prompt+completion, "{}", "{}",
			clientKey, "", "", ip, name); err != nil {
			t.Fatalf("InsertUsageHistory: %v", err)
		}
	}
	insert("openai", "gpt-x", "sk-****abcd", "192.168.1.10", "Hermes", 100, 50)
	insert("gemini", "flash", "sk-****abcd", "192.168.1.10", "Hermes", 10, 5)
	insert("openai", "gpt-x", "sk-****wxyz", "10.0.0.5", "Claude Code", 7, 3)

	since := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	summary, err := repo.GetClientUsageSummary(since, 50)
	if err != nil {
		t.Fatalf("GetClientUsageSummary: %v", err)
	}
	if len(summary) != 2 {
		t.Fatalf("summary rows = %d, want 2: %+v", len(summary), summary)
	}
	top := summary[0]
	if top.ClientName != "Hermes" || top.ClientIP != "192.168.1.10" || top.Requests != 2 || top.TotalTokens != 165 {
		t.Errorf("top summary = %+v, want Hermes/192.168.1.10/2 req/165 tokens", top)
	}

	recent, err := repo.GetRecentClientUsage(since, "", "10.0.0.5", 50)
	if err != nil {
		t.Fatalf("GetRecentClientUsage by IP: %v", err)
	}
	if len(recent) != 1 || recent[0].ClientName != "Claude Code" || recent[0].Provider != "openai" || recent[0].TotalTokens != 10 {
		t.Errorf("recent by IP = %+v, want one Claude Code/openai/10-token row", recent)
	}

	recent, err = repo.GetRecentClientUsage(since, "sk-****abcd", "", 50)
	if err != nil {
		t.Fatalf("GetRecentClientUsage by key: %v", err)
	}
	if len(recent) != 2 {
		t.Errorf("recent by key rows = %d, want 2", len(recent))
	}
}
