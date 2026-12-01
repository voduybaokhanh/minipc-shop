package web

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
)

const tokenTTL = time.Hour

var b64 = base64.RawURLEncoding

// MintToken builds an HS256 JWT in the exact shape Kong's jwt plugin accepts for consumer
// key iss: header {alg,typ}, claims {iss, exp, sub}.
func MintToken(secret []byte, iss string, now time.Time) (token string, exp time.Time, err error) {
	sub := make([]byte, 8)
	if _, err = rand.Read(sub); err != nil {
		return "", time.Time{}, fmt.Errorf("random visitor id: %w", err)
	}
	exp = now.Add(tokenTTL).UTC()
	claims, err := json.Marshal(map[string]any{"iss": iss, "sub": "visitor-" + hex.EncodeToString(sub), "exp": exp.Unix()})
	if err != nil {
		return "", time.Time{}, err
	}
	signing := b64.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`)) + "." + b64.EncodeToString(claims)
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(signing))
	return signing + "." + b64.EncodeToString(mac.Sum(nil)), exp, nil
}
