// Package crypto encrypts connection secrets with AES-256-GCM.
//
// Envelope: version(1B) | key_id(1B) | nonce(12B) | ciphertext+tag
// The connection ID is used as additional authenticated data, so a secret
// can't be copied onto another connection.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"errors"
)

const version = 1

type Keyring struct {
	current byte
	keys    map[byte]cipher.AEAD
}

// KeyID derives a 1-byte id from the key so old envelopes find their key.
func keyID(k []byte) byte {
	h := sha256.Sum256(k)
	return h[0]
}

func New(current []byte, old ...[]byte) (*Keyring, error) {
	kr := &Keyring{keys: map[byte]cipher.AEAD{}}
	add := func(k []byte) (byte, error) {
		block, err := aes.NewCipher(k)
		if err != nil {
			return 0, err
		}
		g, err := cipher.NewGCM(block)
		if err != nil {
			return 0, err
		}
		id := keyID(k)
		kr.keys[id] = g
		return id, nil
	}
	for _, k := range old {
		if len(k) > 0 {
			if _, err := add(k); err != nil {
				return nil, err
			}
		}
	}
	id, err := add(current)
	if err != nil {
		return nil, err
	}
	kr.current = id
	return kr, nil
}

func (k *Keyring) Encrypt(plain, aad []byte) ([]byte, error) {
	g := k.keys[k.current]
	nonce := make([]byte, g.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	out := append([]byte{version, k.current}, nonce...)
	return g.Seal(out, nonce, plain, aad), nil
}

var ErrDecrypt = errors.New("cannot decrypt secret (wrong master key?)")

func (k *Keyring) Decrypt(env, aad []byte) ([]byte, error) {
	if len(env) < 2+12+16 || env[0] != version {
		return nil, ErrDecrypt
	}
	g, ok := k.keys[env[1]]
	if !ok {
		return nil, ErrDecrypt
	}
	nonce := env[2 : 2+g.NonceSize()]
	plain, err := g.Open(nil, nonce, env[2+g.NonceSize():], aad)
	if err != nil {
		return nil, ErrDecrypt
	}
	return plain, nil
}

// NeedsRotation reports whether env was sealed with a non-current key.
func (k *Keyring) NeedsRotation(env []byte) bool {
	return len(env) > 1 && env[1] != k.current
}
