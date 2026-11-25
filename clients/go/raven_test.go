package raven

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCriticalSendsAlert(t *testing.T) {
	var got Alert
	var idem string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer k" {
			w.WriteHeader(401)
			return
		}
		idem = r.Header.Get("Idempotency-Key")
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(202)
		_, _ = w.Write([]byte(`{"alertId":"a1","deliveries":[{"id":"d1","destination":"ops","channel":"discord","status":"pending"}]}`))
	}))
	defer srv.Close()

	rv := New(srv.URL, "k")
	res, err := rv.Critical(context.Background(), "Down", "db-1", Tags("db"), Meta("env", "prod"), Dedupe("db-down"), Markdown())
	if err != nil {
		t.Fatal(err)
	}
	if res.AlertID != "a1" || len(res.Deliveries) != 1 {
		t.Fatalf("bad result %+v", res)
	}
	if got.Level != Critical || got.Tags[0] != "db" || got.Metadata["env"] != "prod" || got.DedupeKey != "db-down" || got.Format != "markdown" {
		t.Fatalf("bad body %+v", got)
	}
	if len(idem) != 36 {
		t.Fatalf("idempotency key %q", idem)
	}
}

func TestErrorsAreTyped(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "4")
		w.WriteHeader(429)
		_, _ = w.Write([]byte(`{"code":"rate_limited","detail":"slow down"}`))
	}))
	defer srv.Close()
	_, err := New(srv.URL, "k").Info(context.Background(), "x", "y")
	e, ok := err.(*Error)
	if !ok || e.Status != 429 || e.Code != "rate_limited" || e.RetryAfter.Seconds() != 4 {
		t.Fatalf("got %#v", err)
	}
}
