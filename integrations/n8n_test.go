package integrations

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestInvoiceWebhook(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.Header.Get("X-Webhook-Secret") != "test-secret" {
			t.Error("wrong method or secret")
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Error(err)
			return
		}
		f, _, err := r.FormFile("file")
		if err != nil {
			t.Error(err)
			return
		}
		defer f.Close()
		b, _ := io.ReadAll(f)
		if string(b) != "%PDF-test" || r.FormValue("business_id") != "business-1" || r.FormValue("request_id") != "req-1" {
			t.Error("incorrect multipart request")
		}
		io.WriteString(w, `{"success":true,"request_id":"req-1","invoice":{"invoice_number":"INV-1"}}`)
	}))
	defer s.Close()
	c := New(Config{URLs: map[string]string{"invoice": s.URL}, Secret: "test-secret", AllowHTTP: true})
	var out map[string]any
	if err := c.Invoice(context.Background(), "invoice", "test.pdf", []byte("%PDF-test"), map[string]string{"request_id": "req-1", "business_id": "business-1"}, &out); err != nil {
		t.Fatal(err)
	}
	if out["success"] != true {
		t.Fatal("response not decoded")
	}
}
func TestNoRedirectSecretLeak(t *testing.T) {
	leaked := false
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { leaked = true }))
	defer other.Close()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, other.URL, 307) }))
	defer s.Close()
	c := New(Config{URLs: map[string]string{"chat": s.URL}, Secret: "secret", AllowHTTP: true})
	var out any
	if err := c.JSON(context.Background(), "chat", map[string]string{"message": "x"}, &out); err == nil {
		t.Fatal("redirect accepted")
	}
	if leaked {
		t.Fatal("secret sent to redirect")
	}
}
func TestInvalidResponses(t *testing.T) {
	for _, body := range []string{`{"ok":true} {}`, strings.Repeat("x", maxResponse+1)} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, body) }))
		c := New(Config{URLs: map[string]string{"x": s.URL}, AllowHTTP: true})
		var out any
		if c.JSON(context.Background(), "x", nil, &out) != ErrBadResponse {
			t.Error("invalid response accepted")
		}
		s.Close()
	}
}
func TestJSONAndTimeout(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var v map[string]any
		json.NewDecoder(r.Body).Decode(&v)
		if v["message"] != "hello" {
			t.Error("missing message")
		}
		io.WriteString(w, `{"success":true,"answer":"ok"}`)
	}))
	defer s.Close()
	c := New(Config{URLs: map[string]string{"chat": s.URL}, AllowHTTP: true, Timeout: time.Second})
	var out map[string]any
	if e := c.JSON(context.Background(), "chat", map[string]string{"message": "hello"}, &out); e != nil || out["answer"] != "ok" {
		t.Fatal(e)
	}
}
