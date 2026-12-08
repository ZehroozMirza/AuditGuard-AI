// Package workflowauth issues short-lived, purpose-bound workflow tokens.
// Tokens do not replace the separate internal API key.
package workflowauth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

type Claims struct {
	BusinessID string `json:"business_id"`
	UserID     string `json:"user_id"`
	RequestID  string `json:"request_id"`
	Purpose    string `json:"purpose"`
	Expires    int64  `json:"exp"`
}

func validSecret(s []byte) bool { return len(s) >= 32 }
func Issue(secret []byte, c Claims, now time.Time) (string, error) {
	if !validSecret(secret) || c.BusinessID == "" || c.UserID == "" || c.RequestID == "" || c.Purpose == "" || c.Expires <= now.Unix() || c.Expires > now.Add(15*time.Minute).Unix() {
		return "", errors.New("invalid workflow scope")
	}
	b, e := json.Marshal(c)
	if e != nil {
		return "", e
	}
	payload := base64.RawURLEncoding.EncodeToString(b)
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(payload))
	return payload + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}
func Verify(secret []byte, token, purpose string, now time.Time) (Claims, error) {
	var c Claims
	if !validSecret(secret) || len(token) > 4096 {
		return c, errors.New("invalid workflow token")
	}
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return c, errors.New("invalid workflow token")
	}
	sig, e := base64.RawURLEncoding.DecodeString(parts[1])
	if e != nil {
		return c, errors.New("invalid workflow token")
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(parts[0]))
	if !hmac.Equal(sig, mac.Sum(nil)) {
		return c, errors.New("invalid workflow token")
	}
	b, e := base64.RawURLEncoding.DecodeString(parts[0])
	if e != nil || json.Unmarshal(b, &c) != nil || c.BusinessID == "" || c.UserID == "" || c.RequestID == "" || c.Purpose != purpose || c.Expires <= now.Unix() || c.Expires > now.Add(15*time.Minute).Unix() {
		return Claims{}, errors.New("invalid or expired workflow token")
	}
	return c, nil
}
