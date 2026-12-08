# Invoice integration

See [README](README.md) for configuration. Existing `.env` settings are never returned to the browser. `DEMO_N8N_INVOICE_ENABLED` applies only to the optional synthetic preview; live mode calls n8n on valid new uploads once MongoDB is ready. Other optional n8n URLs in `.env.example` are reserved, not required for invoice processing.

## Browser → Go (live)

All data endpoints require the workspace HTTP Basic credentials; use TLS outside localhost. Mutations also require `X-AuditGuard-Request: 1` (sent by the frontend).

| Endpoint | Contract |
|---|---|
| `GET /api/health` | Public mode and MongoDB reachability; no credentials. |
| `POST /api/invoices/upload`, `POST /api/invoices/bulk-upload` | Multipart `file` or repeated `files`. Result: `{"demo":false,"results":[{"name":"a.pdf","status":"saved","invoice_id":"…","message":"Invoice and audit report saved"}]}`. `existing` links to an earlier import. `failed` contains a per-file `error`. |
| `GET /api/invoices?page=1` | 25 newest invoice summaries per page plus `more`. |
| `GET /api/invoices/{id}` | Saved extracted fields, audit and processing metadata, scoped to the configured business. |
| `GET /api/dashboard` | MongoDB aggregation: `totals`, `months`, `suppliers`, separated by currency. Decimal128 values are serialized as decimal strings. |

## Go → n8n

Go posts the validated document as multipart `file` with detected MIME type, along with `request_id`, `ticket_id` (same generated ID), `user_id`, `business_id`, `source`, `title`, and `description`. The webhook credential header is `X-Webhook-Secret`, not the n8n management API key. Use HTTPS; development allows HTTP for compatibility. No original document is stored by Go.

Return JSON with `success: true`, the echoed non-null `request_id` and `invoice`. The vendor-format workflow below needs no schema changes:

```json
{"success":true,"request_id":"<echo request_id>","invoice":{"invoice_number":"EX-001","vendor_name":"Example Ltd","invoice_date":"08 March 2025","customer_name":"Example Buyer","individual_item_descriptions":["Component"],"quantity_and_unit_prices":[{"quantity":1,"unit_price_excl_vat":"£33.92","unit_price_incl_vat":"£40.70"}],"subtotal":"£33.92","tax_amount":"£6.78","total_payable_amount":"£40.70","currency":"GBP"},"audit_findings":{"incorrect_calculations":false,"notes":"Review against source"},"requires_human_review":true}
```

The canonical alternative uses `supplier.name`, ISO date, `items`, `financials.grand_total` and numeric financial amounts with optional `audit` and `processing`. CGST, SGST and IGST contribute to the identified GST metric only when present; generic tax is never inferred to be GST. Invalid responses do not create invoice records. The server assigns scope and database identifiers. [Future internal AI tools](workflows/INTERNAL_API.md) are specifications only.
