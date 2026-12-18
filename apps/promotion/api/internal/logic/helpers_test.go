package logic

import (
	"crypto/rand"
	"strings"
	"testing"
)

func TestSignedCode(t *testing.T) {
	key := make([]byte, 32)
	rand.Read(key)
	code := signCode(key, 98765, 36)
	id, n, err := parseCode(key, " "+strings.ToLower(code)+" ")
	if err != nil || id != 98765 || n != 36 {
		t.Fatal("round trip", err)
	}
	for _, bad := range []string{"", strings.Repeat("x", 65), signCode(key, 0, 1), signCode(key, 1, 0), strings.Replace(code, "-10-", "-11-", 1), code + "X"} {
		if _, _, err := parseCode(key, bad); err == nil {
			t.Error("accepted invalid code")
		}
	}
	rand.Read(key)
	if _, _, err := parseCode(key, code); err == nil {
		t.Error("accepted different key")
	}
}
