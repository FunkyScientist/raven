package attachments

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestBlocked(t *testing.T) {
	for ip, want := range map[string]bool{
		"127.0.0.1": true, "10.1.2.3": true, "192.168.0.1": true, "169.254.169.254": true, "::1": true,
		"fd00::1": true, "100.64.0.1": true, "0.0.0.0": true, "::ffff:127.0.0.1": true,
		"1.1.1.1": false, "93.184.216.34": false, "2606:4700::1111": false,
	} {
		if got := blocked(netip.MustParseAddr(ip)); got != want {
			t.Errorf("%s: blocked=%v, want %v", ip, got, want)
		}
	}
}

func TestFetchRefusesLocalhost(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("secret")) }))
	defer srv.Close()
	_, err := NewFetcher().Fetch(context.Background(), srv.URL+"/x.txt", 1<<20)
	if !errors.Is(err, ErrBlockedAddress) {
		t.Fatalf("expected blocked, got %v", err)
	}
	for _, u := range []string{"file:///etc/passwd", "ftp://x/y", "http://user:pw@example.com/"} {
		if _, err := NewFetcher().Fetch(context.Background(), u, 1<<20); err == nil {
			t.Errorf("%s should be refused", u)
		}
	}
}

func TestFetchRedirectToLocalBlocked(t *testing.T) {
	inner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("internal")) }))
	defer inner.Close()
	outer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, inner.URL, 302) }))
	defer outer.Close()
	f := NewFetcher()
	f.AllowPrivate = true // let the first hop through…
	res, err := f.Fetch(context.Background(), outer.URL, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	f.AllowPrivate = false // …and confirm the dialer check applies on every hop
	if _, err := f.Fetch(context.Background(), outer.URL, 1<<20); !errors.Is(err, ErrBlockedAddress) {
		t.Fatalf("expected blocked, got %v", err)
	}
}
