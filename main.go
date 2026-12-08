package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"auditguard/integrations"
	"auditguard/invoices"

	"crypto/sha256"
	"github.com/joho/godotenv"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.mongodb.org/mongo-driver/mongo/readpref"
	_ "golang.org/x/image/webp"
)

type M = map[string]interface{}
type Server struct {
	demo     bool
	mu       sync.RWMutex
	invoices []M
	client   *mongo.Client
	db       *mongo.Database
	http     *http.Client
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
func id() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
func respond(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, code int, msg string) { respond(w, code, M{"error": msg}) }
func num(v interface{}) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case json.Number:
		n, _ := x.Float64()
		return n
	}
	return 0
}
func obj(v interface{}) M {
	if x, ok := v.(map[string]interface{}); ok {
		return x
	}
	if x, ok := v.(M); ok {
		return x
	}
	return M{}
}
func str(v interface{}) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
func (s *Server) list() []M {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]M, len(s.invoices))
	copy(out, s.invoices)
	return out
}
func seed() []M {
	names := []string{"Apex Steel Works", "Meridian Office Co.", "Northern Logistics", "Greenline Packaging", "Vertex Industrial"}
	products := []string{"Steel rods", "Printer paper", "Freight services", "Packaging boxes", "Machine parts"}
	rows := []M{}
	for i := 0; i < 18; i++ {
		amount := float64(18000 + i*3200)
		status := "verified"
		finding := ""
		if i == 2 {
			status = "warning"
			finding = "Invoice number matches another supplier invoice; review before payment."
		}
		if i == 8 {
			status = "critical"
			finding = "Recorded total differs from calculated line total."
		}
		n := fmt.Sprintf("INV-2026-%03d", i+1)
		if i == 2 {
			n = "INV-2026-002"
		}
		rows = append(rows, M{"id": fmt.Sprintf("demo-%02d", i+1), "invoice_number": n, "invoice_date": fmt.Sprintf("2026-%02d-%02d", 1+i%12, 1+i%27), "currency": "INR", "invoice_type": "purchase", "source": []string{"manual", "gmail", "bulk"}[i%3], "supplier": M{"name": names[i%5], "gstin": nil}, "buyer": M{"name": "Demo Manufacturing"}, "items": []M{{"name": products[i%5], "quantity": 100, "unit": "unit", "unit_price": amount / 118, "taxable_value": amount / 1.18, "tax_rate": 18, "total": amount}}, "financials": M{"grand_total": amount, "taxable_amount": amount / 1.18, "cgst": amount * 0.09 / 1.18, "sgst": amount * 0.09 / 1.18}, "payment": M{"status": []string{"paid", "pending", "unknown"}[i%3]}, "audit": M{"status": status, "findings": []string{finding}, "potential_loss": map[bool]float64{true: 3200, false: 0}[i == 8]}, "missing_fields": []string{"supplier.gstin", "due_date"}, "synthetic": true})
	}
	return rows
}
func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	db := "not required"
	if !s.demo {
		db = "disconnected"
		if s.client != nil {
			ctx, c := context.WithTimeout(r.Context(), 2*time.Second)
			defer c()
			if s.client.Ping(ctx, readpref.Primary()) == nil {
				db = "connected"
			}
		}
	}
	mode := "live"
	if s.demo {
		mode = "demo"
	}
	respond(w, 200, M{"backend": "ok", "database": db, "n8n": "not checked", "ai": "unknown", "mode": mode,
		"demo_invoice_webhook_enabled":    s.demo && strings.EqualFold(os.Getenv("DEMO_N8N_INVOICE_ENABLED"), "true"),
		"demo_invoice_webhook_configured": strings.TrimSpace(os.Getenv("N8N_INVOICE_ANALYSIS_WEBHOOK")) != ""})
}
func (s *Server) api(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	p := r.URL.Path
	if p == "/api/health" {
		s.health(w, r)
		return
	}
	// Live routes never fall back to the synthetic workspace.
	if !s.demo {
		s.live(w, r)
		return
	}
	if strings.HasPrefix(p, "/api/internal/") {
		fail(w, 503, "Internal workflow APIs are not implemented")
		return
	}
	switch {
	case p == "/api/invoices" && r.Method == "GET":
		respond(w, 200, M{"invoices": s.list()})
	case strings.HasPrefix(p, "/api/invoices/") && r.Method == "GET":
		key := strings.TrimPrefix(p, "/api/invoices/")
		for _, v := range s.list() {
			if v["id"] == key {
				respond(w, 200, v)
				return
			}
		}
		fail(w, 404, "Invoice not found")
	case strings.HasPrefix(p, "/api/invoices/") && r.Method == "DELETE":
		key := strings.TrimPrefix(p, "/api/invoices/")
		s.mu.Lock()
		found := false
		for i, v := range s.invoices {
			if v["id"] == key {
				s.invoices = append(s.invoices[:i], s.invoices[i+1:]...)
				found = true
				break
			}
		}
		s.mu.Unlock()
		if !found {
			fail(w, 404, "Invoice not found")
			return
		}
		respond(w, 200, M{"success": true})
	case p == "/api/invoices/upload" && r.Method == "POST":
		s.upload(w, r)
	case p == "/api/invoices/bulk-upload" && r.Method == "POST":
		s.upload(w, r)
	case p == "/api/invoices/sync-email" && r.Method == "POST":
		fail(w, 503, "Gmail authorization is managed by n8n and has not been configured. No email was fetched.")
	case p == "/api/chat" && r.Method == "POST":
		var q struct {
			Message string `json:"message"`
		}
		if json.NewDecoder(io.LimitReader(r.Body, 65536)).Decode(&q) != nil || strings.TrimSpace(q.Message) == "" {
			fail(w, 400, "Message is required")
			return
		}
		rows := s.list()
		total := 0.0
		for _, v := range rows {
			total += num(obj(v["financials"])["grand_total"])
		}
		respond(w, 200, M{"success": true, "answer": fmt.Sprintf("**Synthetic demo response** — the demo currently contains %d invoices with a combined recorded value of ₹%.2f. This is a fixed example, not a live AI analysis. Configure the chat webhook and complete authorization for live answers.", len(rows), total), "sources": []interface{}{}, "suggested_questions": []string{"Show all duplicate invoices", "How much GST is recorded this month?"}})
	case p == "/api/reports/generate" && r.Method == "POST":
		s.demoReport(w, r)
	case p == "/api/suppliers/analyse" && r.Method == "POST":
		respond(w, 200, M{"success": true, "message": "Synthetic demo: price comparisons require matching specifications, units and tax treatment. No savings estimate is asserted."})
	default:
		fail(w, 404, "Endpoint not found")
	}
}
func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.ParseInt(env("MAX_UPLOAD_MB", "20"), 10, 64)
	if limit < 1 || limit > 100 {
		limit = 20
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit<<20)
	if err := r.ParseMultipartForm(limit << 20); err != nil {
		fail(w, 400, "Invalid upload or file exceeds size limit")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	files := r.MultipartForm.File["file"]
	if len(files) == 0 {
		files = r.MultipartForm.File["files"]
	}
	if len(files) == 0 {
		fail(w, 400, "Select a PDF, JPEG, PNG or WebP image")
		return
	}
	results := []M{}
	for _, f := range files {
		result := M{"name": f.Filename, "status": "failed"}
		func() {
			file, e := f.Open()
			if e != nil {
				result["error"] = "Cannot read file"
				return
			}
			defer file.Close()
			data, e := io.ReadAll(io.LimitReader(file, (limit<<20)+1))
			if e != nil || int64(len(data)) > limit<<20 {
				result["error"] = "File too large"
				return
			}
			_, e = validateDocument(data)
			if e != nil {
				result["error"] = e.Error()
				return
			}
			if s.demo && !strings.EqualFold(os.Getenv("DEMO_N8N_INVOICE_ENABLED"), "true") {
				result["status"] = "demo"
				result["message"] = "File validated only. Set DEMO_N8N_INVOICE_ENABLED=true and configure N8N_INVOICE_ANALYSIS_WEBHOOK in .env, then restart the server to analyse it."
				return
			}
			s.analyseUpload(r.Context(), f.Filename, data, result)
		}()
		results = append(results, result)
	}
	respond(w, 200, M{"results": results, "demo": s.demo})
}

func validateDocument(data []byte) (string, error) {
	typ := http.DetectContentType(data)
	if typ == "application/pdf" {
		return typ, nil
	}
	if typ != "image/jpeg" && typ != "image/png" && typ != "image/webp" {
		return "", fmt.Errorf("Unsupported file content. Upload a PDF, JPEG, PNG, or WebP image")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > 20_000_000 {
		return "", fmt.Errorf("Invalid image or image exceeds 20 megapixels")
	}
	expected := map[string]string{"jpeg": "image/jpeg", "png": "image/png", "webp": "image/webp"}
	if expected[format] != typ {
		return "", fmt.Errorf("Image content does not match its detected type")
	}
	if _, decoded, err := image.Decode(bytes.NewReader(data)); err != nil || decoded != format {
		return "", fmt.Errorf("Image is corrupted or incomplete")
	}
	return typ, nil
}

func (s *Server) analyseUpload(ctx context.Context, filename string, data []byte, result M) {
	timeout, err := strconv.Atoi(env("N8N_TIMEOUT_SECONDS", "300"))
	if err != nil || timeout < 1 || timeout > 900 {
		timeout = 300
	}
	client := integrations.New(integrations.Config{
		Timeout:   time.Duration(timeout) * time.Second,
		Secret:    os.Getenv("N8N_WEBHOOK_SECRET"),
		URLs:      map[string]string{"invoice": os.Getenv("N8N_INVOICE_ANALYSIS_WEBHOOK")},
		AllowHTTP: env("APP_ENV", "development") == "development",
	})
	requestID := id()
	business, user := "demo", "demo"
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	if !s.demo {
		business, user = workspace(), os.Getenv("WORKSPACE_USER")
		if os.Getenv("N8N_WEBHOOK_SECRET") == "" {
			result["error"] = "Set N8N_WEBHOOK_SECRET before uploading"
			return
		}
		if saved, err := s.byHash(ctx, digest); err == nil {
			existing(result, saved)
			return
		} else if !errors.Is(err, mongo.ErrNoDocuments) {
			result["error"] = "Could not check MongoDB for an existing import"
			return
		}
	}

	var response map[string]any
	err = client.Invoice(ctx, "invoice", filename, data, map[string]string{
		"request_id": requestID, "user_id": user, "business_id": business,
		"source": "manual", "ticket_id": requestID,
		"title": "Invoice Image Analysis", "description": "Extract invoice information for human review.",
	}, &response)
	if err != nil {
		result["error"] = err.Error()
		return
	}
	raw, err := json.Marshal(response)
	if err != nil {
		result["error"] = "Invalid invoice analysis response"
		return
	}
	raw, err = invoices.Normalize(raw, requestID)
	if err != nil {
		result["error"] = "n8n response did not match the invoice analysis contract"
		return
	}
	analysis, err := invoices.Parse(raw, requestID)
	if err != nil {
		result["error"] = "n8n response did not match the invoice analysis contract"
		return
	}
	if !s.demo {
		s.saveAnalysis(ctx, digest, filename, analysis, result)
		return
	}
	var normalized map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&normalized); err != nil {
		result["error"] = "Invalid invoice analysis response"
		return
	}
	invoice := obj(normalized["invoice"])
	for _, key := range []string{"_id", "id", "business_id", "user_id"} {
		delete(invoice, key)
	}
	result["status"] = "analysed"
	result["message"] = "n8n returned a validated invoice. Demo mode does not save this result."
	result["invoice"] = invoice
	result["audit"] = normalized["audit"]
}
func main() {
	if err := loadEnv(".env"); err != nil {
		log.Fatal("Cannot read .env: check its permissions and format")
	}
	demo := strings.EqualFold(env("DEMO_MODE", "false"), "true")
	timeout, _ := strconv.Atoi(env("N8N_TIMEOUT_SECONDS", "300"))
	if timeout < 1 {
		timeout = 300
	}
	s := &Server{demo: demo, http: &http.Client{Timeout: time.Duration(timeout) * time.Second}}
	if demo {
		s.invoices = seed()
	} else if uri := os.Getenv("MONGODB_URI"); uri != "" {
		ctx, c := context.WithTimeout(context.Background(), 5*time.Second)
		defer c()
		client, e := mongo.Connect(ctx, options.Client().ApplyURI(uri).SetServerSelectionTimeout(3*time.Second))
		if e == nil {
			s.client = client
			s.db = client.Database(env("MONGODB_DATABASE", "auditguard"))
			if err := s.ensureIndexes(ctx); err != nil {
				log.Print("MongoDB indexes unavailable; verify database connection and permissions")
			}
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/", s.api)
	mux.Handle("/", http.FileServer(http.Dir("static")))
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src https://fonts.gstatic.com; script-src 'self'; img-src 'self' data:; base-uri 'none'; frame-ancestors 'none'")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			origin := r.Header.Get("Origin")
			if origin != "" && origin != "http://"+r.Host && origin != "https://"+r.Host {
				fail(w, http.StatusForbidden, "Cross-origin request rejected")
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
	port := env("PORT", "8080")
	log.Printf("AuditGuard listening on :%s (demo=%v)", port, demo)
	srv := &http.Server{Addr: ":" + port, Handler: handler, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 5 * time.Minute, WriteTimeout: 6 * time.Minute, IdleTimeout: 60 * time.Second}
	log.Fatal(srv.ListenAndServe())
}

// Existing process environment takes precedence; a missing .env is allowed.
// Do not expose parser errors, which can contain configuration values.
func loadEnv(path string) error {
	err := godotenv.Load(path)
	if err == nil || errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return errors.New("invalid environment file")
}
