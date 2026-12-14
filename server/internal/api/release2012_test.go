package api

import (
	"net/http"
	"strings"
	"testing"
)

func TestLeavingFeasibilityStartsAFreshRental(t *testing.T) {
	env := newTestEnv(t)
	env.seedOptions()
	anon := &sessionClient{t: t, server: env.server, client: newAnonymousClient(t)}
	person := decode[struct {
		Data Person `json:"data"`
	}](t, env.admin.mustDo(http.MethodPost, "/api/v1/personnel", map[string]any{"name": "Alice"}, 201)).Data
	item := env.createItem(map[string]any{"name": "Lens", "status": "Loaned", "personnel_id": person.ID,
		"sent_date": "2026-01-02", "return_date": "2026-02-01", "note": "old rental"})
	item = decode[itemEnvelope](t, env.admin.mustDo(http.MethodPatch, itemPath(item.ID),
		map[string]any{"version": item.Version, "status": "Feasibility"}, 200)).Data
	if item.Note != "old rental" {
		t.Fatal("a return must keep the previous rental's details")
	}
	// Without a renter the new rental is refused instead of reusing Alice.
	anon.mustDo(http.MethodPatch, itemPath(item.ID), map[string]any{"version": item.Version, "status": "Loaned"}, 400)
	// A new rental with only a renter and a sent date starts clean: no old
	// return date (it would be overdue at once) and no old note.
	item = decode[itemEnvelope](t, anon.mustDo(http.MethodPatch, itemPath(item.ID), map[string]any{
		"version": item.Version, "status": "Loaned", "personnel_id": person.ID, "sent_date": "2026-12-14",
	}, 200)).Data
	if item.ReturnDate != nil || item.Note != "" || item.SentDate == nil || *item.SentDate != "2026-12-14" {
		t.Fatalf("new rental inherited old details: return=%v note=%q sent=%v", item.ReturnDate, item.Note, item.SentDate)
	}
}

func TestResolveRejectsOversizedCodes(t *testing.T) {
	env := newTestEnv(t)
	anon := &sessionClient{t: t, server: env.server, client: newAnonymousClient(t)}
	anon.mustDo(http.MethodPost, "/api/v1/items/resolve", map[string]any{"codes": []string{strings.Repeat("A", 200)}}, 400)
	anon.mustDo(http.MethodPost, "/api/v1/items/resolve", map[string]any{"codes": []string{"PV-001"}}, 200)
}

func TestSessionStateAndCSRFTokenAfterReload(t *testing.T) {
	env := newTestEnv(t)
	_, header, _ := env.admin.doFull(http.MethodGet, "/api/v1/auth/me", nil)
	if header.Get("X-CSRF-Token") == "" || header.Get("X-CSRF-Token") != env.admin.csrf {
		t.Fatalf("/auth/me must return the session's CSRF token, got %q", header.Get("X-CSRF-Token"))
	}
	env.exec("UPDATE sessions SET expires_at = '2000-01-01T00:00:00Z'")
	status, header, _ := env.admin.doFull(http.MethodGet, "/api/v1/items", nil)
	if status != http.StatusOK || header.Get("X-Sklad-Session") != "expired" {
		t.Fatalf("expired session not reported: status=%d header=%q", status, header.Get("X-Sklad-Session"))
	}
}
