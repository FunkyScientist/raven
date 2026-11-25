package discord

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/FunkyScientist/raven/internal/core"
	"github.com/FunkyScientist/raven/internal/providers"
)

func conn(url string) *core.Connection {
	s, _ := json.Marshal(Secret{WebhookURL: url})
	return &core.Connection{ID: uuid.New(), Kind: core.Discord, Secret: s, Config: json.RawMessage(`{}`)}
}

func msg() *core.Message {
	return &core.Message{AlertID: uuid.New(), Project: "shop", Level: core.Critical, Subject: "Payment sync failed",
		Body: "Stripe 500", CreatedAt: time.Now(), Metadata: map[string]any{"env": "prod"}}
}

func TestSendAndClassify(t *testing.T) {
	var got payload
	status := 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("wait") != "true" {
			t.Error("missing wait=true")
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &got)
		if status == 429 {
			w.Header().Set("Retry-After", "1.5")
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"id":"123"}`))
	}))
	defer srv.Close()

	p := New()
	d := &core.Destination{Target: json.RawMessage(`{}`)}
	res, err := p.Send(context.Background(), conn(srv.URL), d, msg())
	if err != nil || res.ProviderMessageID != "123" {
		t.Fatalf("send: %v %+v", err, res)
	}
	if !strings.Contains(got.Embeds[0].Title, "Payment sync failed") || got.Embeds[0].Color != 0xEF4444 {
		t.Fatalf("bad embed: %+v", got.Embeds[0])
	}
	if got.AllowedMentions["parse"] == nil {
		t.Fatal("allowed_mentions.parse must be set")
	}

	for code, want := range map[int]providers.ErrClass{404: providers.ErrAuth, 429: providers.ErrRateLimited, 503: providers.ErrTransient, 413: providers.ErrPermanent} {
		status = code
		_, err := p.Send(context.Background(), conn(srv.URL), d, msg())
		cls, after := providers.Classify(err)
		if cls != want {
			t.Errorf("%d: class %v, want %v", code, cls, want)
		}
		if code == 429 && after != 1500*time.Millisecond {
			t.Errorf("retry after = %v", after)
		}
	}
}

func TestValidate(t *testing.T) {
	p := New()
	if err := p.ValidateConfig(nil, json.RawMessage(`{"webhook_url":"https://discord.com/api/webhooks/123/abc-DEF_9"}`)); err != nil {
		t.Fatal(err)
	}
	if err := p.ValidateConfig(nil, json.RawMessage(`{"webhook_url":"https://evil.com/x"}`)); err == nil {
		t.Fatal("accepted non-discord URL")
	}
}
