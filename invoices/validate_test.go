package invoices

import (
	"go.mongodb.org/mongo-driver/bson/primitive"
	"strings"
	"testing"
)

const valid = `{"success":true,"request_id":"r1","invoice":{"id":"evil","business_id":"evil","invoice_number":"INV-1","invoice_date":"2026-01-01","currency":"INR","supplier":{"name":"Supplier"},"financials":{"grand_total":123456789.12},"items":[{"unit_price":1.23}]} }`

func TestParseDecimalAndOwnership(t *testing.T) {
	v, e := Parse([]byte(valid), "r1")
	if e != nil {
		t.Fatal(e)
	}
	if _, ok := v.Invoice["business_id"]; ok {
		t.Fatal("workflow controls tenant")
	}
	d, ok := v.Invoice["financials"].(map[string]any)["grand_total"].(primitive.Decimal128)
	if !ok || d.String() != "123456789.12" {
		t.Fatal("incorrect decimal", d)
	}
}
func TestRejectBadResponses(t *testing.T) {
	for _, s := range []string{strings.Replace(valid, `"r1"`, `"wrong"`, 1), strings.Replace(valid, `123456789.12`, `"123"`, 1), strings.Replace(valid, `"INR"`, `"INR<script>"`, 1), strings.Replace(valid, `"id":"evil"`, `"$where":"evil"`, 1), valid + `{}`} {
		if _, e := Parse([]byte(s), "r1"); e == nil {
			t.Fatal("accepted invalid response")
		}
	}
}

func TestNormalizeGeminiInvoice(t *testing.T) {
	raw := `{"success":true,"request_id":"r1","invoice":{"invoice_number":"GB1","vendor_name":"Example Ltd","invoice_date":"08 March 2025","customer_name":"Example Buyer","individual_item_descriptions":["Toothbrush"],"quantity_and_unit_prices":[{"quantity":1,"unit_price_excl_vat":"£33.92","unit_price_incl_vat":"£40.70"}],"subtotal":"£33.92","tax_amount":"£6.78","total_payable_amount":"£40.70","currency":"GBP"},"audit_findings":{"incorrect_calculations":false,"notes":"Review required"},"requires_human_review":true}`
	normalized, err := Normalize([]byte(raw), "r1")
	if err != nil {
		t.Fatal(err)
	}
	got, err := Parse(normalized, "r1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Invoice["invoice_date"] != "2025-03-08" || got.Invoice["currency"] != "GBP" || got.Invoice["invoice_type"] != nil {
		t.Fatal("incorrect normalized fields")
	}
	financials := got.Invoice["financials"].(map[string]any)
	if financials["grand_total"].(primitive.Decimal128).String() != "40.70" || financials["tax_amount"].(primitive.Decimal128).String() != "6.78" || financials["taxable_amount"] != nil {
		t.Fatal("incorrect normalized monetary values")
	}
	if _, err := Normalize([]byte(strings.Replace(raw, `£40.70`, `₹40.70`, 1)), "r1"); err == nil {
		t.Fatal("accepted wrong currency symbol")
	}
	if _, err := Normalize([]byte(raw), "other"); err == nil {
		t.Fatal("accepted wrong request id")
	}
}
