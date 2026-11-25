package auth

import (
	"strings"
	"testing"
	"time"
)

func TestPasswordRoundTrip(t *testing.T) {
	h, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if ok, rehash, err := VerifyPassword("correct horse battery", h); !ok || rehash || err != nil {
		t.Fatalf("verify: ok=%v rehash=%v err=%v", ok, rehash, err)
	}
	if ok, _, _ := VerifyPassword("wrong", h); ok {
		t.Fatal("wrong password accepted")
	}
}

func TestValidatePassword(t *testing.T) {
	for pw, ok := range map[string]bool{"short": false, "password1234": false, "a-much-better-passphrase": true} {
		if (ValidatePassword(pw) == nil) != ok {
			t.Errorf("%q: want ok=%v", pw, ok)
		}
	}
}

func TestAPIKey(t *testing.T) {
	k := NewAPIKey()
	if !strings.HasPrefix(k, "rvn_live_") || len(k) != 41 {
		t.Fatalf("bad key %q", k)
	}
}

func TestAccountDelay(t *testing.T) {
	now := time.Now()
	var recent []Attempt
	for range 4 {
		recent = append(recent, Attempt{At: now})
	}
	if AccountDelay(recent, now) != 0 {
		t.Fatal("4 failures should not delay")
	}
	recent = append(recent, Attempt{At: now}, Attempt{At: now})
	if d := AccountDelay(recent, now); d != 2*time.Second {
		t.Fatalf("6 failures: got %v", d)
	}
	recent = append([]Attempt{{Success: true, At: now}}, recent...)
	if AccountDelay(recent, now) != 0 {
		t.Fatal("success resets")
	}
}
