package crypto

import (
	"bytes"
	"crypto/rand"
	"testing"
)

func key() []byte { b := make([]byte, 32); _, _ = rand.Read(b); return b }

func TestRoundTripAndAAD(t *testing.T) {
	kr, _ := New(key())
	env, err := kr.Encrypt([]byte(`{"password":"x"}`), []byte("conn-1"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := kr.Decrypt(env, []byte("conn-1"))
	if err != nil || !bytes.Equal(got, []byte(`{"password":"x"}`)) {
		t.Fatalf("decrypt: %v %s", err, got)
	}
	if _, err := kr.Decrypt(env, []byte("conn-2")); err == nil {
		t.Fatal("decrypted with wrong AAD")
	}
}

func TestRotation(t *testing.T) {
	oldKey, newKey := key(), key()
	old, _ := New(oldKey)
	env, _ := old.Encrypt([]byte("s"), nil)
	kr, _ := New(newKey, oldKey)
	if !kr.NeedsRotation(env) {
		t.Fatal("should need rotation")
	}
	if _, err := kr.Decrypt(env, nil); err != nil {
		t.Fatal(err)
	}
	fresh, _ := New(newKey)
	if _, err := fresh.Decrypt(env, nil); err == nil {
		t.Fatal("decrypted without old key")
	}
}
