package graph

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/FunkyScientist/raven/internal/core"
	"github.com/FunkyScientist/raven/internal/providers"
)

func TestSendInlineAndLarge(t *testing.T) {
	var sent map[string]any
	var uploaded int
	var mode string
	mux := http.NewServeMux()
	mux.HandleFunc("POST /tenant/oauth2/v2.0/token", func(w http.ResponseWriter, r *http.Request) {
		if mode == "badauth" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"error":"invalid_client","error_description":"AADSTS7000215: Invalid client secret provided."}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"tok","token_type":"Bearer","expires_in":3600}`))
	})
	mux.HandleFunc("POST /users/alerts@x.com/sendMail", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(401)
			return
		}
		if mode == "throttle" {
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(429)
			return
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &sent)
		w.WriteHeader(202)
	})
	var srv *httptest.Server
	mux.HandleFunc("POST /users/alerts@x.com/messages", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"draft1"}`))
	})
	mux.HandleFunc("POST /users/alerts@x.com/messages/draft1/attachments/createUploadSession", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"uploadUrl":"` + srv.URL + `/upload"}`))
	})
	mux.HandleFunc("PUT /upload", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		uploaded += len(b)
		w.WriteHeader(200)
	})
	mux.HandleFunc("POST /users/alerts@x.com/messages/draft1/send", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(202) })
	srv = httptest.NewServer(mux)
	defer srv.Close()

	p := New()
	p.GraphURL, p.LoginURL = srv.URL, srv.URL
	conn := &core.Connection{ID: uuid.New(), Kind: core.Graph,
		Config: json.RawMessage(`{"tenant_id":"tenant","client_id":"00000000-0000-0000-0000-000000000000","sender":"alerts@x.com"}`),
		Secret: json.RawMessage(`{"client_secret":"s"}`)}
	dest := &core.Destination{Target: json.RawMessage(`{"to":["a@x.com"]}`)}

	dir := t.TempDir()
	small := filepath.Join(dir, "small.txt")
	_ = os.WriteFile(small, []byte("hello"), 0o600)
	m := &core.Message{AlertID: uuid.New(), Project: "shop", Level: core.Critical, Subject: "Down", Body: "**bold**", Format: core.Markdown, CreatedAt: time.Now(),
		Attachments: []core.Attachment{{Filename: "small.txt", ContentType: "text/plain", Size: 5, Path: small}}}

	if err := p.HealthCheck(context.Background(), conn); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Send(context.Background(), conn, dest, m); err != nil {
		t.Fatal(err)
	}
	msg := sent["message"].(map[string]any)
	if !strings.Contains(msg["subject"].(string), "[CRITICAL] Down") || len(msg["attachments"].([]any)) != 1 {
		t.Fatalf("bad message: %v", msg["subject"])
	}
	if !strings.Contains(msg["body"].(map[string]any)["content"].(string), "<strong>bold</strong>") {
		t.Fatal("markdown not rendered")
	}

	big := filepath.Join(dir, "big.bin")
	_ = os.WriteFile(big, make([]byte, 4<<20), 0o600)
	m.Attachments = []core.Attachment{{Filename: "big.bin", ContentType: "application/octet-stream", Size: 4 << 20, Path: big}}
	if _, err := p.Send(context.Background(), conn, dest, m); err != nil {
		t.Fatal(err)
	}
	if uploaded != 4<<20 {
		t.Fatalf("uploaded %d bytes", uploaded)
	}

	mode = "throttle"
	m.Attachments = nil
	_, err := p.Send(context.Background(), conn, dest, m)
	if cls, after := providers.Classify(err); cls != providers.ErrRateLimited || after != 7*time.Second {
		t.Fatalf("throttle: %v %v", cls, after)
	}

	mode = "badauth"
	err = p.HealthCheck(context.Background(), conn)
	if cls, _ := providers.Classify(err); cls != providers.ErrAuth || !strings.Contains(err.Error(), "Invalid client secret") {
		t.Fatalf("badauth: %v", err)
	}
}
