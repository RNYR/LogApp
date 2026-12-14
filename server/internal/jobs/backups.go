package jobs

import (
	"context"
	"log/slog"
	"time"
)

type BackupStore interface {
	BackupDB(context.Context) (string, error)
}

// latestBackup is optionally implemented by the store. When the newest backup
// is younger than the interval, the first backup waits for the remainder:
// otherwise a crash-restart loop would replace weeks of daily backups (only
// DefaultDBBackupRetention are kept) with copies of the current state.
type latestBackup interface {
	LatestBackupAt() time.Time
}

// logPruner is optionally implemented by the store: old scan events and
// delivery records are deleted before each backup.
type logPruner interface {
	PruneLogs(context.Context) (int64, error)
}

// StartBackups makes a consistent SQLite backup at startup (unless a recent one
// exists) and after each interval. Failed attempts retry after one minute.
// Cancellation interrupts an active backup.
func StartBackups(ctx context.Context, st BackupStore, log *slog.Logger, interval time.Duration) {
	runBackups(ctx, st, log, interval, time.Minute)
}
func runBackups(ctx context.Context, st BackupStore, log *slog.Logger, interval, retry time.Duration) {
	if lb, ok := st.(latestBackup); ok {
		if last := lb.LatestBackupAt(); !last.IsZero() {
			if wait := interval - time.Since(last); wait > 0 {
				log.Info("recent database backup found; next backup scheduled", "last_backup", last, "next_backup_in", wait.Round(time.Second))
				timer := time.NewTimer(wait)
				select {
				case <-ctx.Done():
					timer.Stop()
					return
				case <-timer.C:
				}
			}
		}
	}
	for ctx.Err() == nil {
		attempt, cancel := context.WithTimeout(ctx, 5*time.Minute)
		if p, ok := st.(logPruner); ok {
			if n, err := p.PruneLogs(attempt); err != nil {
				log.Warn("pruning old log rows failed", "error", err)
			} else if n > 0 {
				log.Info("pruned old log rows", "rows", n)
			}
		}
		path, err := st.BackupDB(attempt)
		cancel()
		if ctx.Err() != nil {
			return
		}
		delay := interval
		if err != nil {
			log.Error("database backup failed; retrying", "error", err, "retry_after", retry)
			delay = retry
		} else {
			log.Info("database backup completed", "path", path, "next_backup_in", interval)
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
