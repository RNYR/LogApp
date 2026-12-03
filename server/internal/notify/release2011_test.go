package notify

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestDiscordEscapesMarkdownInUserText(t *testing.T) {
	t.Parallel()
	server, fake := newFakeDiscord(t, []int{http.StatusOK}, nil)
	client, err := NewDiscord(DiscordOptions{WebhookURL: webhookFor(server), Now: testClock})
	if err != nil {
		t.Fatalf("NewDiscord: %v", err)
	}
	if _, err := client.Send(context.Background(), Report{
		Kind: KindRental, Locale: "en", GeneratedAt: testClock(),
		Items: []Item{{AssetTag: "PV-001", Name: "**Lens**", Renter: "_Bob_", Note: "[Return form](https://evil.example)"}},
	}); err != nil {
		t.Fatalf("Send: %v", err)
	}
	payloads, _ := fake.snapshot()
	item := payloads[0].Embeds[1]
	if item.Description != `\*\*Lens\*\*` {
		t.Fatalf("name not escaped: %q", item.Description)
	}
	var note, renter string
	for _, f := range item.Fields {
		switch f.Name {
		case "Note":
			note = f.Value
		case "Rented to", "Renter":
			renter = f.Value
		}
	}
	if note != `\[Return form\]\(https://evil.example\)` {
		t.Fatalf("masked link survived: %q (fields %+v)", note, item.Fields)
	}
	if renter != "" && !strings.Contains(renter, `\_Bob\_`) {
		t.Fatalf("renter not escaped: %q", renter)
	}
}
