package app

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
)

// Sealer encrypts secrets kept in the database (a wallet's Pluggy secret)
// with the server key APP_DATA_KEY: AES-256-GCM, a random nonce per value.
// A database dump or backup alone does not reveal them.
type Sealer struct{ aead cipher.AEAD }

// NewSealer takes the key as 64 hex characters (32 bytes).
func NewSealer(hexKey string) (*Sealer, error) {
	key, err := hex.DecodeString(strings.TrimSpace(hexKey))
	if err != nil || len(key) != 32 {
		return nil, errors.New("APP_DATA_KEY precisa ter 64 caracteres hexadecimais (32 bytes); gere com: openssl rand -hex 32")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Sealer{aead: aead}, nil
}

// Seal returns nonce || ciphertext.
func (s *Sealer) Seal(plain string) []byte {
	nonce := make([]byte, s.aead.NonceSize())
	rand.Read(nonce)
	return s.aead.Seal(nonce, nonce, []byte(plain), nil)
}

func (s *Sealer) Open(sealed []byte) (string, error) {
	n := s.aead.NonceSize()
	if len(sealed) < n {
		return "", errors.New("segredo cifrado inválido")
	}
	plain, err := s.aead.Open(nil, sealed[:n], sealed[n:], nil)
	if err != nil {
		return "", errors.New("segredo cifrado inválido (APP_DATA_KEY mudou?)")
	}
	return string(plain), nil
}
