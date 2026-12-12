// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package db

import (
	json "encoding/json/v2"
	"testing"
	"time"
)

// A usage read proving quota is back releases the 429 account cooldown and
// every per-model lock (decolua d70dace), so a reset done outside the
// gateway takes effect immediately instead of at the old deadline.
func TestReleaseRateLimitLocks_Clears429State(t *testing.T) {
	repo, cleanup := setupHealthConnTestDB(t)
	defer cleanup()
	insertTestConn(t, repo)

	until := time.Now().UTC().Add(time.Hour)
	if err := repo.LockConnectionRateLimit("conn-1", until, 3, 429, "quota exhausted"); err != nil {
		t.Fatalf("LockConnectionRateLimit: %v", err)
	}
	repo.LockConnectionModel("conn-1", "some-model", 3600, 3)

	released, err := repo.ReleaseRateLimitLocks("conn-1", time.Now().UTC().Add(time.Second))
	if err != nil || !released {
		t.Fatalf("ReleaseRateLimitLocks = %v, %v; want true, nil", released, err)
	}
	raw := readConnData(t, repo, "conn-1")
	if _, ok := ConnectionCooldownUntil(raw); ok {
		t.Error("rateLimitedUntil still set after release")
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		t.Fatalf("decode data: %v", err)
	}
	if data["status"] != "active" || data["lastError"] != nil {
		t.Errorf("status/lastError = %v/%v, want active/nil", data["status"], data["lastError"])
	}
	if locked, _ := repo.IsConnectionModelLocked("conn-1", "some-model"); locked {
		t.Error("model lock still active after release")
	}
}

// Only 429 releases: a 401 is a credential verdict, and a 429 stamped after
// the usage read began is newer evidence than the read.
func TestReleaseRateLimitLocks_Only429AndNotFresher(t *testing.T) {
	repo, cleanup := setupHealthConnTestDB(t)
	defer cleanup()
	insertTestConn(t, repo)

	if err := repo.LockConnectionRateLimit("conn-1", time.Now().UTC().Add(time.Hour), 1, 401, "bad key"); err != nil {
		t.Fatalf("LockConnectionRateLimit: %v", err)
	}
	if released, err := repo.ReleaseRateLimitLocks("conn-1", time.Now().UTC().Add(time.Second)); err != nil || released {
		t.Errorf("401 release = %v, %v; want false, nil", released, err)
	}

	if err := repo.LockConnectionRateLimit("conn-1", time.Now().UTC().Add(time.Hour), 1, 429, "quota"); err != nil {
		t.Fatalf("LockConnectionRateLimit: %v", err)
	}
	// Read began before this 429 was stamped: the lock must survive.
	if released, err := repo.ReleaseRateLimitLocks("conn-1", time.Now().UTC().Add(-time.Minute)); err != nil || released {
		t.Errorf("fresh-429 release = %v, %v; want false, nil", released, err)
	}
	if _, ok := ConnectionCooldownUntil(readConnData(t, repo, "conn-1")); !ok {
		t.Error("cooldown cleared despite the fresher 429")
	}
}
