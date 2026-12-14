package jobs

import (
	"context"
	"testing"
	"time"

	"sklad/server/internal/notify"
)

func TestPartialOrPermanentFailuresAreNotRetried(t *testing.T) {
	t.Parallel()
	for name, setup := range map[string]func(*jobsEnv){
		"partly delivered": func(env *jobsEnv) {
			env.fake.result = notify.Result{Messages: 1}
			env.fake.err = &notify.DeliveryError{Status: 503, Message: "second message failed"}
		},
		"permanent": func(env *jobsEnv) {
			env.fake.err = &notify.DeliveryError{Status: 404, Permanent: true, Message: "Unknown Webhook"}
		},
	} {
		t.Run(name, func(t *testing.T) {
			env := newJobsEnv(t)
			env.seedSettings(testWebhook, true, "en", 11, 0)
			env.insertItem("PV-001", "Camera A", "2026-03-01", false)
			setup(env)
			scheduler := env.newScheduler(0)
			ctx := context.Background()
			if !scheduler.tickDue(ctx) {
				t.Fatal("run should be due")
			}
			scheduler.runDaily(ctx)
			later := env.fixedNow.Add(2 * dailyRetryDelay)
			scheduler.now = func() time.Time { return later }
			if scheduler.tickDue(ctx) {
				t.Fatal("this failure must not be retried today")
			}
		})
	}
}
