package crypto

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"testing"
)

func TestSecrets(t *testing.T) {
	key := make([]byte, 32)
	rand.Read(key)
	box, e := New(hex.EncodeToString(key))
	if e != nil {
		t.Fatal(e)
	}
	s := "sk-bf-" + rand.Text()
	a := box.Encrypt(s)
	if a == box.Encrypt(s) || strings.Contains(a, s) {
		t.Fatal("nonce")
	}
	if v, e := box.Decrypt(a); e != nil || v != s {
		t.Fatal(e)
	}
	if _, e = box.Decrypt(a[:len(a)-4] + "AAAA"); e == nil {
		t.Fatal("tamper")
	}
	if Mask(s) != s[:10]+"..."+s[len(s)-4:] || len(Hash(s)) != 64 {
		t.Fatal("mask/hash")
	}
	for _, prefix := range []string{"sk-", "Bearer ", "x-api-key: ", "ghp_"} {
		v := rand.Text()
		if strings.Contains(Redact(prefix+v), v) {
			t.Fatal(prefix)
		}
	}
}
