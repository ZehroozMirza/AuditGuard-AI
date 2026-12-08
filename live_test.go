package main

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// Optional round trip against an explicitly provided MongoDB. The generated scope
// keeps test rows out of business workspaces; the webhook only receives a fixture.
func TestLiveWorkspaceRoundTrip(t *testing.T) {
	if os.Getenv("TEST_LIVE_MONGO") != "1" {
		t.Skip("set TEST_LIVE_MONGO=1 to use configured MongoDB")
	}
	if err := loadEnv(".env"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(os.Getenv("MONGODB_URI")).SetServerSelectionTimeout(5*time.Second))
	if err != nil {
		t.Fatal("Could not initialize MongoDB")
	}
	defer client.Disconnect(ctx)
	s := &Server{db: client.Database(env("MONGODB_DATABASE", "auditguard"))}
	scope := "test-" + id()
	t.Setenv("WORKSPACE_ID", scope)
	t.Setenv("WORKSPACE_USER", "test")
	t.Setenv("WORKSPACE_PASSWORD", "fixture-password")
	defer s.records().DeleteMany(ctx, bson.M{"business_id": scope})
	calls := 0
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		requestID := r.FormValue("request_id")
		if r.FormValue("business_id") != scope {
			t.Error("incorrect business scope")
		}
		respond(w, 200, M{"success": true, "request_id": requestID, "invoice": M{"invoice_number": "FIXTURE", "currency": "GBP", "vendor_name": "Fixture Ltd", "customer_name": "Test", "invoice_date": "08 March 2025", "subtotal": "£33.92", "tax_amount": "£6.78", "total_payable_amount": "£40.70", "individual_item_descriptions": []string{}, "quantity_and_unit_prices": []any{}}, "audit_findings": M{"notes": "Fixture note"}, "requires_human_review": true})
	}))
	defer hook.Close()
	t.Setenv("N8N_INVOICE_ANALYSIS_WEBHOOK", hook.URL)
	t.Setenv("N8N_WEBHOOK_SECRET", "fixture")
	t.Setenv("APP_ENV", "development")
	invoke := func(r *http.Request) *httptest.ResponseRecorder {
		r.SetBasicAuth("test", "fixture-password")
		r.Header.Set("X-AuditGuard-Request", "1")
		w := httptest.NewRecorder()
		s.api(w, r)
		if w.Code != 200 {
			t.Fatalf("%s: %s", r.URL.Path, w.Body.String())
		}
		return w
	}
	var key string
	for _, status := range []string{"saved", "existing"} {
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		part, _ := form.CreateFormFile("files", "fixture.pdf")
		part.Write([]byte("%PDF-1.4\nfixture\n%%EOF"))
		form.Close()
		r := httptest.NewRequest("POST", "/api/invoices/bulk-upload", &body)
		r.Header.Set("Content-Type", form.FormDataContentType())
		var output struct {
			Results []M `json:"results"`
		}
		w := invoke(r)
		json.Unmarshal(w.Body.Bytes(), &output)
		if len(output.Results) != 1 || output.Results[0]["status"] != status {
			t.Fatal(w.Body.String())
		}
		key = str(output.Results[0]["invoice_id"])
	}
	if calls != 1 {
		t.Fatal("repeat upload invoked n8n")
	}
	for path, text := range map[string]string{"/api/invoices": "FIXTURE", "/api/invoices/" + key: "Fixture note", "/api/dashboard": "6.78"} {
		w := invoke(httptest.NewRequest("GET", path, nil))
		if !strings.Contains(w.Body.String(), text) {
			t.Fatalf("missing %s", text)
		}
	}

	dashboard := invoke(httptest.NewRequest("GET", "/api/dashboard", nil))
	var summary struct {
		Totals            []M `json:"totals"`
		Months, Suppliers []M
	}
	if err := json.Unmarshal(dashboard.Body.Bytes(), &summary); err != nil {
		t.Fatal(err)
	}
	if len(summary.Totals) != 1 || summary.Totals[0]["_id"] != "GBP" || summary.Totals[0]["amount"] != "40.70" || summary.Totals[0]["tax"] != "6.78" || summary.Totals[0]["gst_records"] != float64(0) || len(summary.Months) != 1 || len(summary.Suppliers) != 1 {
		t.Fatal("incorrect dashboard groups or tax classification")
	}
	t.Setenv("WORKSPACE_ID", scope+"-other")
	r := httptest.NewRequest("GET", "/api/invoices/"+key, nil)
	r.SetBasicAuth("test", "fixture-password")
	w := httptest.NewRecorder()
	s.api(w, r)
	if w.Code != 404 {
		t.Fatal("record visible outside its workspace")
	}
}
