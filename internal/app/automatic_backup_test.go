package app

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"
	"time"
)

func TestScheduledBackupPolicyAndRetention(t *testing.T) {
	a, h, owner, member, _, _ := adminFixture(t)
	p := func(path string, data any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, testOrigin)
	}
	g := func(path string, c *http.Cookie) requestResult { return do(t, h, "GET", path, nil, c, "") }
	r := g("/api/v1/admin/backups", owner)
	want(t, r, 200)
	defaultPolicy, e := a.readBackupPolicy(context.Background())
	if e != nil || defaultPolicy.IntervalHours != 24 || defaultPolicy.KeepCount != 7 {
		t.Fatal(defaultPolicy, e)
	}
	want(t, p("/api/v1/admin/backup-policy", map[string]int{"intervalHours": 6, "keepCount": 2}, member), 403)
	want(t, p("/api/v1/admin/backup-policy", map[string]int{"intervalHours": 2, "keepCount": 2}, owner), 400)
	want(t, p("/api/v1/admin/backup-policy", map[string]int{"intervalHours": 6, "keepCount": 2}, owner), 200)
	// Manual snapshot must never be removed by the automatic policy.
	want(t, p("/api/v1/admin/backups", map[string]any{}, owner), 202)
	for i := 0; i < 100; i++ {
		a.backupMu.Lock()
		running := a.backupRunning
		a.backupMu.Unlock()
		if !running {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	list, e := a.listBackups()
	if e != nil || len(list) != 1 || list[0].Automatic {
		t.Fatal(list, e)
	}
	manual := list[0].Name
	policy, e := a.readBackupPolicy(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	now := time.Unix(policy.NextDue+1, 0)
	for i := 0; i < 3; i++ {
		a.automaticBackupTick(context.Background(), now)
		now = now.Add(6 * time.Hour)
	}
	list, e = a.listBackups()
	if e != nil || len(list) != 3 {
		t.Fatal(list, e)
	}
	automatic := 0
	seenManual := false
	for _, b := range list {
		if b.Automatic {
			automatic++
		} else if b.Name == manual {
			seenManual = true
		}
		if e = VerifyBackup(context.Background(), filepath.Join(a.cfg.DataDir, "backups", b.Name)); e != nil {
			t.Fatal(e)
		}
	}
	if automatic != 2 || !seenManual {
		t.Fatal(list)
	}
	want(t, p("/api/v1/admin/backups/"+manual+"/verify", map[string]any{}, member), 403)
	want(t, p("/api/v1/admin/backups/"+manual+"/verify", map[string]any{}, owner), 200)
	policy, e = a.readBackupPolicy(context.Background())
	if e != nil || policy.LastSuccess == 0 || policy.LastError != "" {
		t.Fatal(policy, e)
	}
	// Repeating the same claimed time is an idempotent no-op.
	a.automaticBackupTick(context.Background(), now.Add(-6*time.Hour))
	list, e = a.listBackups()
	if len(list) != 3 || e != nil {
		t.Fatal(list, e)
	}
	want(t, p("/api/v1/admin/backup-policy", map[string]int{"intervalHours": 0, "keepCount": 2}, owner), 200)
	a.automaticBackupTick(context.Background(), now.Add(24*time.Hour))
	list, e = a.listBackups()
	if len(list) != 3 || e != nil {
		t.Fatal(list, e)
	}
	overview := read[adminOverview](t, g("/api/v1/admin/overview", owner))
	if overview.BackupBytes <= 0 || overview.MemoryBytes == 0 || overview.BackupPolicy.IntervalHours != 0 {
		t.Fatal(overview)
	}
}
