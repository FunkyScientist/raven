package health

import (
	"errors"
	"testing"

	"github.com/FunkyScientist/raven/internal/providers"
)

func TestNext(t *testing.T) {
	transient := errors.New("timeout")
	auth := providers.Errorf(providers.ErrAuth, "bad creds")

	if s, f := Next(nil, 3); s != Healthy || f != 0 {
		t.Fatalf("ok: %v %d", s, f)
	}
	if s, f := Next(transient, 0); s != Degraded || f != 1 {
		t.Fatalf("1st: %v %d", s, f)
	}
	if s, f := Next(transient, 1); s != Disconnected || f != 2 {
		t.Fatalf("2nd: %v %d", s, f)
	}
	if s, _ := Next(auth, 0); s != NeedsAction {
		t.Fatalf("auth: %v", s)
	}
	if !Disconnected.IsDown() || Degraded.IsDown() || Healthy.IsDown() {
		t.Fatal("IsDown")
	}
}
