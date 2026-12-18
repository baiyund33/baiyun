package handler

import (
	"crypto/rand"
	"encoding/hex"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v4"
)

func TestWebsocketSessionExpiry(t *testing.T) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	secret := hex.EncodeToString(key)
	now := time.Now().Unix()
	for _, exp := range []int64{0, now - 60, now + 60} {
		claims := jwt.MapClaims{"userId": "18"}
		if exp != 0 {
			claims["exp"] = exp
		}
		token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("GET", "/ws?scope=inquiry", nil)
		req.Header.Set("Sec-WebSocket-Protocol", "baiyun, "+token)
		id, until, err := authenticateWS(req, secret)
		if exp > now {
			if err != nil || id != 18 || until.Unix() != exp {
				t.Fatal("valid session rejected")
			}
		} else if err == nil {
			t.Fatal("expired or missing exp accepted")
		}
	}
}
