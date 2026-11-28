package jsonstore

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
)

// Codec transforms file bytes on the way to and from disk (encryption at rest).
type Codec interface {
	Encode(plain []byte) ([]byte, error)
	Decode(raw []byte) ([]byte, error)
}

var magic = []byte("WLENC1\n")

// ErrDecrypt is returned for a wrong key or a modified file.
var ErrDecrypt = errors.New("decryption failed (wrong key or the file was modified)")

// IsEncrypted reports whether raw carries the encrypted-file header.
func IsEncrypted(raw []byte) bool { return len(raw) > len(magic) && bytes.HasPrefix(raw, magic) }

type aesCodec struct{ gcm cipher.AEAD }

// NewAESCodec returns AES-256-GCM with a fresh random IV per write.
// Layout (shared with the TypeScript version): MAGIC | iv(12) | tag(16) | ciphertext.
func NewAESCodec(key []byte) (Codec, error) {
	if len(key) != 32 {
		return nil, errors.New("key must be 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return aesCodec{gcm}, nil
}

func (c aesCodec) Encode(plain []byte) ([]byte, error) {
	iv := make([]byte, 12)
	if _, err := rand.Read(iv); err != nil {
		return nil, err
	}
	sealed := c.gcm.Seal(nil, iv, plain, nil) // ciphertext || tag
	ct, tag := sealed[:len(sealed)-16], sealed[len(sealed)-16:]
	out := make([]byte, 0, len(magic)+12+16+len(ct))
	out = append(append(append(append(out, magic...), iv...), tag...), ct...)
	return out, nil
}

func (c aesCodec) Decode(raw []byte) ([]byte, error) {
	if !IsEncrypted(raw) {
		return raw, nil // tolerate plaintext (mixed state during migration, hand-added files)
	}
	b := raw[len(magic):]
	if len(b) < 28 {
		return nil, ErrDecrypt
	}
	iv, tag, ct := b[:12], b[12:28], b[28:]
	plain, err := c.gcm.Open(nil, iv, append(append([]byte{}, ct...), tag...), nil)
	if err != nil {
		return nil, ErrDecrypt
	}
	return plain, nil
}
