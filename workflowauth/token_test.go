package workflowauth

import (
	"testing"
	"time"
)

func TestTokenScopeAndExpiry(t *testing.T) {
	now := time.Now()
	secret := []byte("a long secret with at least 32 bytes")
	c := Claims{BusinessID: "business-a", UserID: "user-a", RequestID: "request-a", Purpose: "chat", Expires: now.Add(time.Minute).Unix()}
	token, e := Issue(secret, c, now)
	if e != nil {
		t.Fatal(e)
	}
	v, e := Verify(secret, token, "chat", now)
	if e != nil || v.BusinessID != "business-a" {
		t.Fatal(e)
	}
	if _, e = Verify(secret, token, "report", now); e == nil {
		t.Fatal("accepted wrong purpose")
	}
	if _, e = Verify(secret, token, "chat", now.Add(2*time.Minute)); e == nil {
		t.Fatal("accepted expired token")
	}
	if _, e = Verify([]byte("another long secret at least 32 bytes"), token, "chat", now); e == nil {
		t.Fatal("accepted bad signature")
	}
	if _, e = Issue([]byte("short"), c, now); e == nil {
		t.Fatal("accepted short key")
	}
}
