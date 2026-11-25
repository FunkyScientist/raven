// Package auth holds password hashing, token helpers and login throttling.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

type params struct {
	m, t uint32
	p    uint8
}

var current = params{m: 64 * 1024, t: 3, p: 2}

const (
	saltLen = 16
	keyLen  = 32
)

// HashPassword returns an argon2id PHC string.
func HashPassword(pw string) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(pw), salt, current.t, current.m, current.p, keyLen)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, current.m, current.t, current.p, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// VerifyPassword checks pw against a PHC hash. needsRehash is true when the
// stored params are weaker than the current ones.
func VerifyPassword(pw, phc string) (ok, needsRehash bool, err error) {
	parts := strings.Split(phc, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, false, errors.New("unsupported hash")
	}
	var p params
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.m, &p.t, &p.p); err != nil {
		return false, false, err
	}
	b64 := base64.RawStdEncoding
	salt, err := b64.DecodeString(parts[4])
	if err != nil {
		return false, false, err
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil {
		return false, false, err
	}
	got := argon2.IDKey([]byte(pw), salt, p.t, p.m, p.p, uint32(len(want)))
	ok = subtle.ConstantTimeCompare(got, want) == 1
	return ok, ok && (p.m < current.m || p.t < current.t || p.p < current.p), nil
}

// dummyHash is used to keep timing similar when the account doesn't exist.
var dummyHash, _ = HashPassword("raven-dummy-password-for-timing")

// BurnTime runs a verification against a dummy hash.
func BurnTime(pw string) { _, _, _ = VerifyPassword(pw, dummyHash) }

//go:embed common_passwords.txt
var commonList string

var common = func() map[string]bool {
	m := map[string]bool{}
	for _, l := range strings.Split(commonList, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			m[strings.ToLower(l)] = true
		}
	}
	return m
}()

// ValidatePassword enforces the password policy.
func ValidatePassword(pw string) error {
	if len([]rune(pw)) < 12 {
		return errors.New("password must be at least 12 characters")
	}
	if len(pw) > 256 {
		return errors.New("password is too long")
	}
	if common[strings.ToLower(pw)] {
		return errors.New("this password is too common")
	}
	return nil
}

// RandomToken returns n random bytes, base64url encoded.
func RandomToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// HashToken returns sha256(token).
func HashToken(t string) []byte {
	h := sha256.Sum256([]byte(t))
	return h[:]
}

const base62 = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// NewAPIKey returns a key of the form rvn_live_<32 base62 chars>.
func NewAPIKey() string {
	b := make([]byte, 32)
	out := make([]byte, 32)
	_, _ = rand.Read(b)
	for i := range b {
		// rejection-free mapping is fine here: 256 % 62 bias is negligible for 190-bit keys,
		// but use rejection sampling anyway to keep the distribution uniform.
		for b[i] >= 248 {
			var r [1]byte
			_, _ = rand.Read(r[:])
			b[i] = r[0]
		}
		out[i] = base62[b[i]%62]
	}
	return "rvn_live_" + string(out)
}
