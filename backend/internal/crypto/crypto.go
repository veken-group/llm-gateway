package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"regexp"
)

type Box struct{ cipher.AEAD }

func New(s string) (Box, error) {
	b, e := hex.DecodeString(s)
	if e != nil || len(b) != 32 {
		b, e = base64.StdEncoding.DecodeString(s)
		if e != nil {
			b, e = base64.RawStdEncoding.DecodeString(s)
		}
	}
	if e != nil || len(b) != 32 {
		return Box{}, errors.New("expected 32-byte hex/base64 master key")
	}
	a, e := aes.NewCipher(b)
	if e != nil {
		return Box{}, e
	}
	g, e := cipher.NewGCMWithRandomNonce(a)
	return Box{g}, e
}
func (b Box) Encrypt(s string) string {
	if s == "" {
		return ""
	}
	return base64.StdEncoding.EncodeToString(b.Seal(nil, nil, []byte(s), nil))
}
func (b Box) Decrypt(s string) (string, error) {
	if s == "" {
		return "", nil
	}
	v, e := base64.StdEncoding.DecodeString(s)
	if e != nil {
		return "", e
	}
	p, e := b.Open(nil, nil, v, nil)
	return string(p), e
}
func Hash(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func Mask(s string) string {
	if len(s) < 18 {
		return "****"
	}
	return s[:10] + "..." + s[len(s)-4:]
}

var sensitive = regexp.MustCompile(`(?i)sk-[a-z0-9_-]{8,}|bearer\s+[a-z0-9._+/=-]{12,}|ghp_[a-z0-9_-]+|x-api-key["'\s:=]+[^\s"',}]+`)

func Redact(s string) string { return sensitive.ReplaceAllString(s, "[REDACTED]") }
