package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadEnvPreservesExistingEnvironment(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte("AUDITGUARD_TEST_EXISTING=from_file\nAUDITGUARD_TEST_NEW=loaded\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AUDITGUARD_TEST_EXISTING", "from_process")
	t.Setenv("AUDITGUARD_TEST_NEW", "")
	_ = os.Unsetenv("AUDITGUARD_TEST_NEW")
	if err := loadEnv(path); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("AUDITGUARD_TEST_EXISTING") != "from_process" || os.Getenv("AUDITGUARD_TEST_NEW") != "loaded" {
		t.Fatal("incorrect environment loading or precedence")
	}
	if err := loadEnv(filepath.Join(t.TempDir(), "missing")); err != nil {
		t.Fatal(err)
	}
}

func demoServer() *Server { return &Server{demo: true, invoices: seed(), http: http.DefaultClient} }
func TestDemoData(t *testing.T) {
	s := demoServer()
	if len(s.list()) < 15 {
		t.Fatal("insufficient demo invoices")
	}
	seen := map[string]bool{}
	for _, v := range s.list() {
		seen[str(obj(v["supplier"])["name"])] = true
	}
	if len(seen) < 5 {
		t.Fatal("insufficient suppliers")
	}
}

func TestOptInInvoiceWebhook(t *testing.T) {
	var photo bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.White)
	if err := png.Encode(&photo, img); err != nil {
		t.Fatal(err)
	}
	called := false
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		if r.Header.Get("X-Webhook-Secret") != "test-secret" {
			t.Error("missing webhook secret")
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Error(err)
			return
		}
		part, header, err := r.FormFile("file")
		if err != nil {
			t.Error(err)
			return
		}
		part.Close()
		if header.Header.Get("Content-Type") != "image/png" {
			t.Error("incorrect detected content type")
		}
		_ = json.NewEncoder(w).Encode(M{
			"success": true, "request_id": r.FormValue("request_id"),
			"invoice": M{"invoice_number": "TEST-1", "invoice_date": "2026-01-01",
				"currency": "INR", "supplier": M{"name": "Test supplier"},
				"financials": M{"grand_total": 100}, "business_id": "untrusted"},
		})
	}))
	defer hook.Close()
	t.Setenv("DEMO_N8N_INVOICE_ENABLED", "true")
	t.Setenv("N8N_INVOICE_ANALYSIS_WEBHOOK", hook.URL)
	t.Setenv("N8N_WEBHOOK_SECRET", "test-secret")
	t.Setenv("APP_ENV", "development")
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	f, err := form.CreateFormFile("files", "image.png")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.Write(photo.Bytes())
	_ = form.Close()
	req := httptest.NewRequest("POST", "/api/invoices/bulk-upload", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	w := httptest.NewRecorder()
	demoServer().api(w, req)
	if w.Code != 200 || !called || !bytes.Contains(w.Body.Bytes(), []byte(`"status":"analysed"`)) || bytes.Contains(w.Body.Bytes(), []byte("untrusted")) {
		t.Fatalf("unexpected webhook result: %s", w.Body.String())
	}
}
func TestDemoEndpoints(t *testing.T) {
	s := demoServer()
	for _, path := range []string{"/api/health", "/api/invoices", "/api/invoices/demo-01"} {
		w := httptest.NewRecorder()
		s.api(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 {
			t.Fatalf("%s: %d", path, w.Code)
		}
		var v interface{}
		if json.Unmarshal(w.Body.Bytes(), &v) != nil {
			t.Fatalf("invalid JSON: %s", path)
		}
	}
}
func TestLiveFailsClosed(t *testing.T) {
	s := &Server{}
	w := httptest.NewRecorder()
	s.api(w, httptest.NewRequest("GET", "/api/invoices", nil))
	if w.Code != 503 {
		t.Fatalf("expected fail-closed live mode: %d", w.Code)
	}
}
func TestUploadRejectsInvalidContent(t *testing.T) {
	s := demoServer()
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	f, _ := mw.CreateFormFile("files", "invoice.pdf")
	f.Write([]byte("not a pdf"))
	mw.Close()
	r := httptest.NewRequest("POST", "/api/invoices/bulk-upload", &b)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	s.api(w, r)
	var out struct {
		Results []struct {
			Status string `json:"status"`
		} `json:"results"`
	}
	json.Unmarshal(w.Body.Bytes(), &out)
	if len(out.Results) != 1 || out.Results[0].Status != "failed" {
		t.Fatalf("invalid content accepted: %s", w.Body.String())
	}
}

func TestDemoReportAppliesDates(t *testing.T) {
	s := demoServer()
	r := httptest.NewRequest("POST", "/api/reports/generate", bytes.NewBufferString(`{"type":"Monthly expense report","date_from":"2027-01-01","date_to":"2027-12-31"}`))
	w := httptest.NewRecorder()
	s.api(w, r)
	if w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte("Invoice count: 0")) {
		t.Fatalf("unexpected report: %s", w.Body.String())
	}
}

func TestUploadGeminiResponse(t *testing.T) {
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Error(err)
			return
		}
		if r.FormValue("request_id") == "" || r.FormValue("ticket_id") != r.FormValue("request_id") {
			t.Error("missing request correlation")
		}
		_ = json.NewEncoder(w).Encode(M{"success": true, "request_id": r.FormValue("request_id"), "invoice": M{"invoice_number": "GB1", "invoice_date": "08 March 2025", "vendor_name": "Example Ltd", "customer_name": "Buyer", "individual_item_descriptions": []string{"Toothbrush"}, "quantity_and_unit_prices": []M{{"quantity": 1, "unit_price_excl_vat": "£33.92", "unit_price_incl_vat": "£40.70"}}, "subtotal": "£33.92", "tax_amount": "£6.78", "total_payable_amount": "£40.70", "currency": "GBP"}, "audit_findings": M{"notes": "Review required"}, "requires_human_review": true})
	}))
	defer hook.Close()
	t.Setenv("DEMO_N8N_INVOICE_ENABLED", "true")
	t.Setenv("N8N_INVOICE_ANALYSIS_WEBHOOK", hook.URL)
	t.Setenv("APP_ENV", "development")
	var picture bytes.Buffer
	_ = png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 1, 1)))
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	f, _ := form.CreateFormFile("files", "test.png")
	_, _ = f.Write(picture.Bytes())
	_ = form.Close()
	req := httptest.NewRequest("POST", "/api/invoices/upload", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	w := httptest.NewRecorder()
	demoServer().api(w, req)
	var result struct {
		Results []struct {
			Status  string         `json:"status"`
			Invoice map[string]any `json:"invoice"`
		} `json:"results"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Results) != 1 || result.Results[0].Status != "analysed" || result.Results[0].Invoice["currency"] != "GBP" || result.Results[0].Invoice["invoice_date"] != "2025-03-08" {
		t.Fatalf("unexpected response %s", w.Body.String())
	}
}
