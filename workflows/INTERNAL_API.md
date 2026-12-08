# Internal API specification — not implemented

All `/api/internal/*` requests currently return HTTP 503. Before implementing, require both `X-Internal-API-Key` and a short-lived, signed, business-scoped workflow token. Validate the token's signature, expiry, workflow purpose and tenant on every request. Never accept model-supplied tenant IDs as authority or execute arbitrary database queries. Use allowlisted filters and MongoDB aggregation pipelines; financial values must use Decimal128 or minor units.

Intended common search request: `{"filters":{"date_from":"2026-01-01","date_to":"2026-12-31","supplier_name":"Example","product_name":"Steel","invoice_number":null,"min_value":null,"max_value":null,"payment_status":null,"audit_status":null,"hsn_code":null},"limit":20}`.

| Endpoint | Example response |
|---|---|
| POST /api/internal/invoices/search | `{"invoices":[{"id":"...","invoice_number":"INV-1"}]}` |
| POST /api/internal/invoices/ingest | `{"success":true,"invoice_id":"..."}`; request includes validated `invoice`, `audit`, and source metadata |
| POST /api/internal/invoices/duplicates | `{"candidates":[{"invoice_id":"...","reason":"same supplier and invoice number"}]}` |
| POST /api/internal/analytics/expenses | `{"total_minor":10000,"currency":"INR","count":1}` |
| POST /api/internal/analytics/suppliers | `{"suppliers":[{"name":"Example","total_minor":10000,"count":1}]}` |
| POST /api/internal/analytics/product-prices | `{"prices":[{"product":"Steel","unit":"kg","unit_price_minor":50000}]}` |
| POST /api/internal/analytics/taxes | `{"cgst_minor":900,"sgst_minor":900,"igst_minor":0}` |
| POST /api/internal/analytics/payment-status | `{"statuses":[{"status":"pending","count":1,"total_minor":10000}]}` |
| POST /api/internal/purchase-orders/search | `{"purchase_orders":[]}` |

For analytics and duplicate endpoints use the common filter request; ingest instead uses `{"invoice":{},"audit":{},"source":{}}`. IDs and ownership must be created/derived on the server. These examples describe targets, not functioning routes.
