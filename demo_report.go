package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// Demo reports are deterministic summaries of synthetic in-memory records only.
func (s *Server) demoReport(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Type string `json:"type"`
		From string `json:"date_from"`
		To   string `json:"date_to"`
	}
	if json.NewDecoder(io.LimitReader(r.Body, 65536)).Decode(&q) != nil {
		fail(w, 400, "Invalid report request")
		return
	}
	allowed := map[string]bool{"Monthly expense report": true, "Supplier comparison": true, "Financial leakage": true, "GST summary": true, "Purchase report": true, "Executive summary": true}
	if !allowed[q.Type] {
		fail(w, 400, "Unsupported report type")
		return
	}
	for _, v := range []string{q.From, q.To} {
		if v != "" {
			if _, e := time.Parse("2006-01-02", v); e != nil {
				fail(w, 400, "Invalid date range")
				return
			}
		}
	}
	if q.From != "" && q.To != "" && q.From > q.To {
		fail(w, 400, "Invalid date range")
		return
	}
	count := 0
	var total, tax, loss float64
	group := map[string]float64{}
	flags := 0
	for _, v := range s.list() {
		date := str(v["invoice_date"])
		if (q.From != "" && date < q.From) || (q.To != "" && date > q.To) {
			continue
		}
		amount := num(obj(v["financials"])["grand_total"])
		count++
		total += amount
		tax += num(obj(v["financials"])["cgst"]) + num(obj(v["financials"])["sgst"]) + num(obj(v["financials"])["igst"])
		loss += num(obj(v["audit"])["potential_loss"])
		if str(obj(v["audit"])["status"]) != "verified" {
			flags++
		}
		key := str(obj(v["supplier"])["name"])
		if q.Type == "Monthly expense report" && len(date) >= 7 {
			key = date[:7]
		}
		group[key] += amount
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s — synthetic demo\n\nDate range: %s to %s\n\nInvoice count: %d\n\nRecorded value: ₹%.2f\n\nRecorded tax: ₹%.2f\n\nFlagged invoices: %d\n\nPotential loss: ₹%.2f\n", q.Type, orAll(q.From), orAll(q.To), count, total, tax, flags, loss)
	if q.Type == "Supplier comparison" || q.Type == "Monthly expense report" {
		keys := make([]string, 0, len(group))
		for k := range group {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteString("\n| Group | Recorded value |\n| --- | ---: |\n")
		for _, k := range keys {
			fmt.Fprintf(&b, "| %s | ₹%.2f |\n", strings.ReplaceAll(k, "|", "\\|"), group[k])
		}
	}
	b.WriteString("\nSynthetic demo data only; not financial advice.\n")
	respond(w, 200, M{"success": true, "title": q.Type + " — synthetic demo", "markdown": b.String()})
}
func orAll(s string) string {
	if s == "" {
		return "all dates"
	}
	return s
}
