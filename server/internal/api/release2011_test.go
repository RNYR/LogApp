package api

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestReturnDateMustNotPrecedeSentDate(t *testing.T) {
	env := newTestEnv(t)
	env.seedOptions()
	person := decode[struct {
		Data Person `json:"data"`
	}](t, env.admin.mustDo(http.MethodPost, "/api/v1/personnel", map[string]any{"name": "Colleague"}, 201)).Data
	item := env.createItem(map[string]any{"name": "Lens", "status": "Loaned", "personnel_id": person.ID})

	body := env.admin.mustDo(http.MethodPatch, itemPath(item.ID), map[string]any{
		"version": item.Version, "sent_date": "2026-12-10", "return_date": "2026-01-05",
	}, 400)
	if details := strings.Join(errorDetails(t, body), " "); !strings.Contains(details, "return_date must not be before sent_date") {
		t.Fatalf("details = %q", details)
	}
	item = decode[itemEnvelope](t, env.admin.mustDo(http.MethodPatch, itemPath(item.ID), map[string]any{
		"version": item.Version, "sent_date": "2026-12-10", "return_date": "2026-12-10",
	}, 200)).Data
	// Moving only the return date before the stored sent date is caught too.
	env.admin.mustDo(http.MethodPatch, itemPath(item.ID), map[string]any{"version": item.Version, "return_date": "2026-12-09"}, 400)

	// Rows that already hold inverted dates (legacy import) stay editable in
	// other fields; only a change that sets a date is checked.
	env.exec("UPDATE items SET return_date = '2026-01-01' WHERE id = ?", item.ID)
	item = env.getItem(item.ID)
	env.admin.mustDo(http.MethodPatch, itemPath(item.ID), map[string]any{"version": item.Version, "note": "still editable"}, 200)
}

func TestCreatedRentalIsAnnounced(t *testing.T) {
	announcer := &recordingAnnouncer{}
	env := newTestEnv(t, withRentals(announcer))
	env.seedOptions()
	person := decode[struct {
		Data Person `json:"data"`
	}](t, env.admin.mustDo(http.MethodPost, "/api/v1/personnel", map[string]any{"name": "Colleague"}, 201)).Data
	env.createItem(map[string]any{"name": "Camera", "status": "Loaned", "personnel_id": person.ID})
	calls := announcer.take()
	if len(calls) != 1 || len(calls[0].changes) != 1 || calls[0].changes[0].Status != "Loaned" || calls[0].changes[0].PreviousStatus != "" {
		t.Fatalf("calls = %+v", calls)
	}
}

func TestWriteLimiterWindow(t *testing.T) {
	limiter := newWriteLimiter(2, time.Minute)
	start := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	for i := 0; i < 2; i++ {
		if ok, _ := limiter.allow("a", start); !ok {
			t.Fatalf("write %d refused", i)
		}
	}
	if ok, retry := limiter.allow("a", start.Add(10*time.Second)); ok || retry != 50*time.Second {
		t.Fatalf("third write: ok=%v retry=%v", ok, retry)
	}
	if ok, _ := limiter.allow("b", start); !ok {
		t.Fatal("other client refused")
	}
	if ok, _ := limiter.allow("a", start.Add(time.Minute)); !ok {
		t.Fatal("new window refused")
	}
}

func TestAnonymousWritesAreRateLimited(t *testing.T) {
	env := newTestEnv(t)
	env.seedOptions()
	env.api.writeLimiter = newWriteLimiter(1, time.Hour)
	anon := &sessionClient{t: t, server: env.server, client: newAnonymousClient(t)}
	item := env.createItem(map[string]any{"name": "Device"})
	// The first anonymous save is spent (it fails validation, but counts).
	anon.mustDo(http.MethodPatch, itemPath(item.ID), map[string]any{"version": item.Version, "note": "x"}, 400)
	status, header, body := anon.doFull(http.MethodPatch, itemPath(item.ID), map[string]any{"version": item.Version, "note": "x"})
	if status != http.StatusTooManyRequests || header.Get("Retry-After") == "" || errorCode(t, body) != CodeRateLimited {
		t.Fatalf("status=%d retry=%q body=%s", status, header.Get("Retry-After"), body)
	}
	// Signed-in users are never limited.
	env.admin.mustDo(http.MethodPatch, itemPath(item.ID), map[string]any{"version": item.Version, "name": "Device 2"}, 200)
}
