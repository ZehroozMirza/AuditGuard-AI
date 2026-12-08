package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"auditguard/invoices"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// A deployment serves one private business workspace. Browser input cannot choose its scope.
func workspace() string                      { return env("WORKSPACE_ID", "owner") }
func (s *Server) records() *mongo.Collection { return s.db.Collection("invoices") }
func (s *Server) ensureIndexes(ctx context.Context) error {
	_, err := s.records().Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "business_id", Value: 1}, {Key: "file_hash", Value: 1}}, Options: options.Index().SetUnique(true).SetPartialFilterExpression(bson.M{"file_hash": bson.M{"$type": "string"}})},
		{Keys: bson.D{{Key: "business_id", Value: 1}, {Key: "created_at", Value: -1}, {Key: "_id", Value: -1}}},
	})
	return err
}

var indexLock sync.Mutex
var uploadSlots = make(chan struct{}, 2)

func matches(a, b string) bool {
	x, y := sha256.Sum256([]byte(a)), sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(x[:], y[:]) == 1
}
func (s *Server) live(w http.ResponseWriter, r *http.Request) {
	if s.db == nil {
		fail(w, 503, "MongoDB is not configured")
		return
	}
	user, pass := os.Getenv("WORKSPACE_USER"), os.Getenv("WORKSPACE_PASSWORD")
	if user == "" || pass == "" {
		fail(w, 503, "Configure WORKSPACE_USER and WORKSPACE_PASSWORD in .env")
		return
	}
	u, p, ok := r.BasicAuth()
	if !ok || !matches(u, user) || !matches(p, pass) {
		w.Header().Set("WWW-Authenticate", `Basic realm="AuditGuard workspace", charset="UTF-8"`)
		fail(w, 401, "Workspace sign-in required")
		return
	}
	if r.Method != "GET" && r.Header.Get("X-AuditGuard-Request") != "1" {
		fail(w, 403, "Missing workspace request header")
		return
	}
	path := r.URL.Path
	if r.Method == "POST" && (path == "/api/invoices/upload" || path == "/api/invoices/bulk-upload") {
		select {
		case uploadSlots <- struct{}{}:
			defer func() { <-uploadSlots }()
		default:
			fail(w, 429, "Processing capacity reached; retry shortly")
			return
		}
		// Retry index creation if MongoDB was unavailable at startup. Do not ingest without deduplication.
		indexLock.Lock()
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		err := s.ensureIndexes(ctx)
		cancel()
		indexLock.Unlock()
		if err != nil {
			fail(w, 503, "MongoDB is unavailable or its indexes could not be created")
			return
		}
		s.upload(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	scope := bson.M{"business_id": workspace()}
	switch {
	case r.Method == "GET" && path == "/api/dashboard":
		s.summary(ctx, w)
	case r.Method == "GET" && path == "/api/invoices":
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		if page < 1 || page > 100000 {
			page = 1
		}
		cursor, err := s.records().Find(ctx, scope, options.Find().SetSkip(int64(page-1)*25).SetLimit(26).SetSort(bson.D{{Key: "created_at", Value: -1}, {Key: "_id", Value: -1}}).SetProjection(bson.M{"invoice_number": 1, "currency": 1, "supplier.name": 1, "financials.grand_total": 1, "invoice_date": 1, "audit.status": 1}))
		if err != nil {
			fail(w, 503, "Cannot load invoices")
			return
		}
		rows := []bson.M{}
		if err = cursor.All(ctx, &rows); err != nil {
			fail(w, 503, "Cannot read invoices")
			return
		}
		more := len(rows) > 25
		if more {
			rows = rows[:25]
		}
		respond(w, 200, M{"invoices": rows, "more": more})
	case r.Method == "GET" && strings.HasPrefix(path, "/api/invoices/"):
		scope["_id"] = strings.TrimPrefix(path, "/api/invoices/")
		var row bson.M
		err := s.records().FindOne(ctx, scope, options.FindOne().SetProjection(bson.M{"file_hash": 0, "business_id": 0})).Decode(&row)
		if errors.Is(err, mongo.ErrNoDocuments) {
			fail(w, 404, "Invoice not found")
			return
		}
		if err != nil {
			fail(w, 503, "Cannot load report")
			return
		}
		respond(w, 200, row)
	default:
		fail(w, 404, "Unavailable in live workspace")
	}
}
func (s *Server) byHash(ctx context.Context, hash string) (string, error) {
	var row struct {
		ID string `bson:"_id"`
	}
	err := s.records().FindOne(ctx, bson.M{"business_id": workspace(), "file_hash": hash}, options.FindOne().SetProjection(bson.M{"_id": 1})).Decode(&row)
	return row.ID, err
}
func existing(result M, id string) {
	result["status"] = "existing"
	result["message"] = "Document already imported"
	result["invoice_id"] = id
}
func (s *Server) saveAnalysis(ctx context.Context, hash, name string, a *invoices.Analysis, result M) {
	row := a.Invoice
	key := id()
	row["_id"] = key
	row["business_id"] = workspace()
	row["file_hash"] = hash
	row["source_document"] = name
	row["created_at"] = time.Now().UTC()
	row["audit"] = a.Audit
	row["processing"] = a.Processing
	row["request_id"] = a.RequestID
	row["source"] = "manual"
	_, err := s.records().InsertOne(ctx, row)
	if mongo.IsDuplicateKeyError(err) {
		if prior, e := s.byHash(ctx, hash); e == nil {
			existing(result, prior)
			return
		}
	}
	if err != nil {
		result["error"] = "Analysis received but MongoDB did not confirm storage. Retry the document."
		return
	}
	result["status"] = "saved"
	result["invoice_id"] = key
	result["message"] = "Invoice and audit report saved"
}
func (s *Server) summary(ctx context.Context, w http.ResponseWriter) {
	// GST is counted only when a component is present. Generic tax (e.g. VAT) is never relabelled GST.
	gstParts := bson.A{}
	gstValues := bson.A{}
	for _, k := range []string{"cgst", "sgst", "igst"} {
		f := "$financials." + k
		gstParts = append(gstParts, bson.M{"$ifNull": bson.A{f, 0}})
		gstValues = append(gstValues, bson.M{"$isNumber": f})
	}
	gst := bson.M{"$cond": bson.A{bson.M{"$or": gstValues}, bson.M{"$add": gstParts}, nil}}
	group := func(key any) bson.M {
		return bson.M{"$group": bson.M{"_id": key, "count": bson.M{"$sum": 1}, "amount": bson.M{"$sum": "$financials.grand_total"}}}
	}
	totals := group("$currency")
	g := totals["$group"].(bson.M)
	g["gst"] = bson.M{"$sum": "$gst"}
	g["gst_records"] = bson.M{"$sum": bson.M{"$cond": bson.A{bson.M{"$isNumber": "$gst"}, 1, 0}}}
	g["tax"] = bson.M{"$sum": "$tax"}
	g["tax_records"] = bson.M{"$sum": bson.M{"$cond": bson.A{bson.M{"$isNumber": "$tax"}, 1, 0}}}
	// Rank chart rows inside their currency, never across incompatible currencies.
	chart := func(label any, order bson.D, limit int) bson.A {
		return bson.A{
			group(bson.M{"currency": "$currency", "label": label}),
			bson.M{"$group": bson.M{"_id": "$_id.currency", "rows": bson.M{"$topN": bson.M{"n": limit, "sortBy": order, "output": "$$ROOT"}}}},
			bson.M{"$unwind": "$rows"}, bson.M{"$replaceWith": "$rows"},
		}
	}
	pipeline := bson.A{
		bson.M{"$match": bson.M{"business_id": workspace()}}, bson.M{"$set": bson.M{"gst": gst}},
		bson.M{"$set": bson.M{"tax": bson.M{"$ifNull": bson.A{"$financials.tax_amount", "$gst"}}}},
		bson.M{"$facet": bson.M{
			"totals":    bson.A{totals},
			"months":    chart(bson.M{"$substrBytes": bson.A{"$invoice_date", 0, 7}}, bson.D{{Key: "_id.label", Value: -1}}, 12),
			"suppliers": chart("$supplier.name", bson.D{{Key: "amount", Value: -1}, {Key: "_id.label", Value: 1}}, 5),
		}},
	}

	cur, err := s.records().Aggregate(ctx, pipeline)
	if err == nil {
		var rows []bson.M
		err = cur.All(ctx, &rows)
		if err == nil && len(rows) == 1 {
			respond(w, 200, rows[0])
			return
		}
	}
	fail(w, 503, "Cannot calculate dashboard from MongoDB")
}
