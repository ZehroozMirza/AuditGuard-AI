// Package invoices validates untrusted n8n extraction results before storage.
package invoices

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

var currencyRE = regexp.MustCompile(`^[A-Z]{3}$`)
var amountFields = map[string]bool{"unit_price": true, "unit_price_incl_tax": true, "tax_amount": true, "discount": true, "taxable_value": true, "cgst": true, "sgst": true, "igst": true, "cess": true, "total": true, "subtotal": true, "taxable_amount": true, "additional_charges": true, "shipping_charges": true, "round_off": true, "grand_total": true, "advance_payment": true, "outstanding_balance": true, "potential_loss": true}

// Analysis represents the workflow envelope, not a business ownership claim.
type Analysis struct {
	RequestID  string
	Invoice    map[string]any
	Audit      map[string]any
	Processing map[string]any
}

// Parse validates request correlation and required invoice identity, and converts
// monetary JSON numbers to BSON Decimal128 without converting through float64.
func Parse(data []byte, requestID string) (*Analysis, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var envelope map[string]any
	if err := dec.Decode(&envelope); err != nil {
		return nil, errors.New("invalid JSON")
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		return nil, errors.New("invalid trailing JSON")
	}
	if envelope["success"] != true || requestID == "" || envelope["request_id"] != requestID {
		return nil, errors.New("workflow failed or request ID mismatch")
	}
	invoice, ok := envelope["invoice"].(map[string]any)
	if !ok {
		return nil, errors.New("invoice is required")
	}
	number, ok := invoice["invoice_number"].(string)
	if !ok || strings.TrimSpace(number) == "" || len(number) > 200 {
		return nil, errors.New("invoice number is required")
	}
	supplier, ok := invoice["supplier"].(map[string]any)
	if !ok {
		return nil, errors.New("supplier is required")
	}
	name, ok := supplier["name"].(string)
	if !ok || strings.TrimSpace(name) == "" || len(name) > 300 {
		return nil, errors.New("supplier name is required")
	}
	if date, ok := invoice["invoice_date"].(string); !ok {
		return nil, errors.New("invoice date is required")
	} else if _, err := time.Parse("2006-01-02", date); err != nil {
		return nil, errors.New("invalid invoice date")
	}
	currency, ok := invoice["currency"].(string)
	if !ok || !currencyRE.MatchString(currency) {
		return nil, errors.New("invalid currency")
	}
	financials, ok := invoice["financials"].(map[string]any)
	if !ok || financials["grand_total"] == nil {
		return nil, errors.New("grand total is required")
	}
	if _, ok := financials["grand_total"].(json.Number); !ok {
		return nil, errors.New("grand total must be numeric")
	}
	// Do not allow a workflow to choose its database identity or tenant.
	for _, k := range []string{"_id", "id", "business_id", "user_id"} {
		delete(invoice, k)
	}
	if err := convert(invoice, 0); err != nil {
		return nil, err
	}
	audit, _ := envelope["audit"].(map[string]any)
	if audit != nil {
		if err := convert(audit, 0); err != nil {
			return nil, err
		}
	}
	processing, _ := envelope["processing"].(map[string]any)
	return &Analysis{RequestID: requestID, Invoice: invoice, Audit: audit, Processing: processing}, nil
}
func convert(v any, depth int) error {
	if depth > 20 {
		return errors.New("invoice nesting exceeds limit")
	}
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			if strings.HasPrefix(k, "$") || strings.Contains(k, ".") {
				return errors.New("invalid field name")
			}
			if amountFields[k] && val != nil {
				n, ok := val.(json.Number)
				if !ok {
					return fmt.Errorf("%s must be a number or null", k)
				}
				d, err := primitive.ParseDecimal128(n.String())
				if err != nil || d.IsNaN() || d.IsInf() != 0 {
					return fmt.Errorf("invalid %s", k)
				}
				x[k] = d
				continue
			}
			if err := convert(val, depth+1); err != nil {
				return err
			}
		}
	case []any:
		if len(x) > 2000 {
			return errors.New("too many entries")
		}
		for _, val := range x {
			if err := convert(val, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}
