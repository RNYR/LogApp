package jobs

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"sklad/server/internal/notify"
)

func TestFailedDailyRunIsRetriedTheSameDay(t *testing.T) {
	t.Parallel()
	env := newJobsEnv(t)
	env.seedSettings(testWebhook, true, "en", 11, 0)
	env.insertItem("PV-001", "Camera A", "2026-03-01", false)
	env.fake.err = &notify.DeliveryError{Status: 503, Message: "Discord is down"}

	scheduler := env.newScheduler(0)
	ctx := context.Background()
	if !scheduler.tickDue(ctx) {
		t.Fatal("the check hour has passed: the run is due")
	}
	scheduler.runDaily(ctx)
	if scheduler.tickDue(ctx) {
		t.Fatal("a failed run must wait for the retry delay")
	}

	later := env.fixedNow.Add(dailyRetryDelay + time.Minute)
	scheduler.now = func() time.Time { return later }
	env.fake.err = nil
	if !scheduler.tickDue(ctx) {
		t.Fatal("after the delay the failed run must be retried today")
	}
	scheduler.runDaily(ctx)
	rows := env.deliveries()
	if len(rows) != 1 || rows[0].Status != statusSent {
		t.Fatalf("retry did not deliver: %+v", rows)
	}
	if scheduler.tickDue(ctx) {
		t.Fatal("after a successful run nothing more is due today")
	}
}

type recentBackups struct {
	backupProbe
	latest time.Time
}

func (r *recentBackups) LatestBackupAt() time.Time { return r.latest }

func TestStartupBackupWaitsForARecentBackup(t *testing.T) {
	probe := &recentBackups{backupProbe: backupProbe{calls: make(chan int, 3)}, latest: time.Now()}
	probe.n = 1 // skip the probe's scripted first failure
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		runBackups(ctx, probe, slog.New(slog.NewTextHandler(io.Discard, nil)), 300*time.Millisecond, time.Millisecond)
	}()
	select {
	case <-probe.calls:
		t.Fatal("a backup ran at startup although one was just made")
	case <-time.After(100 * time.Millisecond):
	}
	select {
	case <-probe.calls:
	case <-time.After(2 * time.Second):
		t.Fatal("the backup never ran after the remaining interval")
	}
	cancel()
	<-done
}
