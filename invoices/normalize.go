package invoices

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var formattedAmount = regexp.MustCompile(`^-?(?:[0-9]+|[0-9]{1,3}(?:,[0-9]{3})+)(?:\.[0-9]{1,6})?$`)

// Normalize adapts the explicitly documented n8n Gemini envelope to the
// canonical invoice contract. Ownership is never taken from the workflow.
// The caller must still validate the canonical envelope with Parse.
func Normalize(raw []byte, requestID string) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var body map[string]any
	if err := dec.Decode(&body); err != nil {
		return nil, errors.New("invalid workflow response")
	}
	if body["success"] != true || body["request_id"] != requestID || requestID == "" {
		return nil, errors.New("workflow failed or request ID mismatch")
	}
	inv, ok := body["invoice"].(map[string]any)
	if !ok {
		return nil, errors.New("missing invoice")
	}
	if _, canonical := inv["supplier"]; canonical {
		return raw, nil
	}
	vendor, ok := inv["vendor_name"].(string)
	if !ok || strings.TrimSpace(vendor) == "" {
		return nil, errors.New("missing vendor")
	}
	currency, ok := inv["currency"].(string)
	if !ok || !currencyRE.MatchString(currency) {
		return nil, errors.New("invalid currency")
	}
	date, ok := inv["invoice_date"].(string)
	if !ok {
		return nil, errors.New("missing date")
	}
	parsed := false
	for _, layout := range []string{"2006-01-02", "02 January 2006", "2 January 2006", "02 Jan 2006", "2 Jan 2006"} {
		if d, e := time.Parse(layout, strings.TrimSpace(date)); e == nil {
			date = d.Format("2006-01-02")
			parsed = true
			break
		}
	}
	if !parsed {
		return nil, errors.New("unsupported invoice date")
	}
	descriptions, ok := inv["individual_item_descriptions"].([]any)
	if !ok || len(descriptions) > 2000 {
		return nil, errors.New("invalid item descriptions")
	}
	prices, _ := inv["quantity_and_unit_prices"].([]any)
	if len(prices) > 2000 {
		return nil, errors.New("too many prices")
	}
	items := make([]any, 0, len(descriptions))
	for i, d := range descriptions {
		name, ok := d.(string)
		if !ok || len(name) > 10000 {
			return nil, errors.New("invalid item description")
		}
		item := map[string]any{"name": name, "quantity": nil, "unit": nil, "unit_price": nil, "unit_price_incl_tax": nil}
		if i < len(prices) {
			p, ok := prices[i].(map[string]any)
			if !ok {
				return nil, errors.New("invalid item price")
			}
			if p["quantity"] != nil {
				q, ok := p["quantity"].(json.Number)
				if !ok {
					return nil, errors.New("invalid quantity")
				}
				item["quantity"] = q
			}
			var e error
			item["unit_price"], e = moneyValue(p["unit_price_excl_vat"], currency)
			if e != nil {
				return nil, e
			}
			item["unit_price_incl_tax"], e = moneyValue(p["unit_price_incl_vat"], currency)
			if e != nil {
				return nil, e
			}
		}
		items = append(items, item)
	}
	subtotal, e := moneyValue(inv["subtotal"], currency)
	if e != nil {
		return nil, e
	}
	tax, e := moneyValue(inv["tax_amount"], currency)
	if e != nil {
		return nil, e
	}
	total, e := moneyValue(inv["total_payable_amount"], currency)
	if e != nil || total == nil {
		return nil, errors.New("invalid total amount")
	}
	buyer := map[string]any{"name": inv["customer_name"]}
	fin := map[string]any{"subtotal": subtotal, "taxable_amount": nil, "tax_amount": tax, "grand_total": total}
	// Extracted audit flags are observations, not independent verification.
	findings := []string{}
	status := "review"
	audit, _ := body["audit_findings"].(map[string]any)
	for _, k := range []string{"duplicate_charges", "incorrect_calculations", "suspicious_amounts", "missing_information", "altered_or_inconsistent_details"} {
		if audit[k] == true {
			findings = append(findings, strings.ReplaceAll(k, "_", " "))
		}
	}
	if notes, ok := audit["notes"].(string); ok && len(notes) <= 10000 && notes != "" {
		findings = append(findings, notes)
	}
	out := map[string]any{"success": true, "request_id": requestID, "invoice": map[string]any{"invoice_number": inv["invoice_number"], "invoice_date": date, "currency": currency, "invoice_type": nil, "supplier": map[string]any{"name": vendor}, "buyer": buyer, "items": items, "financials": fin, "payment": map[string]any{"status": "unknown"}, "missing_fields": []string{}, "requires_human_review": true}, "audit": map[string]any{"status": status, "findings": findings, "potential_loss": nil, "workflow_findings": audit}, "processing": body["processing"]}
	return json.Marshal(out)
}
func moneyValue(v any, currency string) (any, error) {
	if v == nil {
		return nil, nil
	}
	var s string
	switch x := v.(type) {
	case json.Number:
		s = x.String()
	case string:
		s = strings.TrimSpace(x)
	default:
		return nil, errors.New("invalid monetary value")
	}
	for symbol, code := range map[string]string{"£": "GBP", "₹": "INR", "€": "EUR", "$": "USD"} {
		if strings.HasPrefix(s, symbol) {
			if currency != code {
				return nil, fmt.Errorf("currency symbol does not match invoice currency")
			}
			s = strings.TrimSpace(strings.TrimPrefix(s, symbol))
			break
		}
	}
	if strings.HasPrefix(s, currency+" ") {
		s = strings.TrimSpace(strings.TrimPrefix(s, currency))
	}
	if !formattedAmount.MatchString(s) {
		return nil, errors.New("invalid monetary value")
	}
	return json.Number(strings.ReplaceAll(s, ",", "")), nil
}
