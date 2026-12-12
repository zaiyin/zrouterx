// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package db

import (
	"context"
	"testing"
	"time"

	"zrouterx/proxy/internal/budget"
)

// Batch 8 (serenhope key groups): the team ceiling is an enforced shared
// pool, not only a notification.
func TestGroupBudgetForKeySharedPool(t *testing.T) {
	repo := openEphemeralSchemaDB(t)
	createTeamRow(t, repo, "grp", "Group", 10, TeamBudgetMonthly)
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	for _, keyID := range []string{"key-a", "key-b"} {
		if _, err := repo.RawDB().Exec(
			`INSERT INTO apiKeys (id, key, name, isActive, createdAt, billingTeamId) VALUES (?, ?, ?, 1, ?, 'grp')`,
			keyID, "sk-"+keyID, keyID, now.Format(time.RFC3339)); err != nil {
			t.Fatalf("seed key %s: %v", keyID, err)
		}
	}
	// Group spend is the sum across keys: 6 + 5 = 11 > 10 cap.
	insertTeamUsage(t, repo, "2026-12-10T00:00:00Z", "sk-key-a", "grp", "success", 10, 10, 6)
	insertTeamUsage(t, repo, "2026-12-11T00:00:00Z", "sk-key-b", "grp", "success", 10, 10, 5)
	// Last month's spend is outside the monthly window.
	insertTeamUsage(t, repo, "2026-11-20T00:00:00Z", "sk-key-a", "grp", "success", 10, 10, 100)

	gb, armed, err := repo.GroupBudgetForKey(context.Background(), "key-a", now)
	if err != nil || !armed {
		t.Fatalf("GroupBudgetForKey armed=%v err=%v", armed, err)
	}
	if gb.LimitMicros != 10_000_000 || gb.SpendMicros != 11_000_000 {
		t.Fatalf("group budget = %+v, want limit 10M spend 11M micros", gb)
	}
	d, _ := budget.CheckGroup(context.Background(), repo, "key-b", now)
	if !d.Refuse {
		t.Error("key-b must be refused once the shared pool is spent, even though its own spend is under the cap")
	}
	// Ungrouped key: unarmed.
	if _, err := repo.RawDB().Exec(
		`INSERT INTO apiKeys (id, key, name, isActive, createdAt) VALUES ('key-c', 'sk-key-c', 'c', 1, ?)`,
		now.Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	if _, armed, _ := repo.GroupBudgetForKey(context.Background(), "key-c", now); armed {
		t.Error("ungrouped key must be unarmed")
	}
}
