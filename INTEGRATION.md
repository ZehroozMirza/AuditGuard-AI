# Integration guide and implementation status

**Live operation remains disabled.** The application does not currently provide live authentication, session authorization, MongoDB persistence, or internal agent APIs. Do not send real documents or configure production use. The new `integrations`, `invoices`, and `workflowauth` packages are tested building blocks, not an end-to-end application. Their tests use local mock HTTP servers; no real n8n connection has been tested. Demo upload can optionally call an n8n invoice webhook when explicitly enabled; see README.

## Environment

Copy `.env.example` to `.env` only if it does not already exist. `go run .` automatically loads `.env` if present, without overriding exported environment variables; Compose also reads `.env` via `env_file`. Restart after edits. Do not commit secrets. Available names: `PORT`, `APP_ENV`, `DEMO_MODE`, `DEMO_N8N_INVOICE_ENABLED`, `MONGODB_URI`, `MONGODB_DATABASE`, `N8N_BASE_URL`, `N8N_API_KEY`, `N8N_WEBHOOK_SECRET`, `N8N_TIMEOUT_SECONDS`, `N8N_INVOICE_ANALYSIS_WEBHOOK`, `N8N_EMAIL_FETCH_WEBHOOK`, `N8N_BULK_ANALYSIS_WEBHOOK`, `N8N_CHAT_WEBHOOK`, `N8N_REPORT_WEBHOOK`, `N8N_SUPPLIER_ANALYSIS_WEBHOOK`, `N8N_HEALTH_WEBHOOK`, `INTERNAL_API_KEY`, `SESSION_SECRET`, `MAX_UPLOAD_MB`. `N8N_API_KEY` is for n8n management only, not webhook authentication. Workflow inference-provider credentials belong in n8n. Existing `.env` is untouched.

The reference project's copied webhook is a ticket router with a different contract; it must not be assumed to be an invoice-analysis workflow. Do not send invoice documents to it without explicitly configuring and authorising an appropriate workflow.

## Intended n8n contracts

The detailed proposed methods, multipart fields, request and response examples are in [workflows/WEBHOOK_CONTRACTS.md](workflows/WEBHOOK_CONTRACTS.md). The proposed internal endpoints, request and response examples are in [workflows/INTERNAL_API.md](workflows/INTERNAL_API.md). **None of these live endpoints are implemented.** The new user-requested schema, invoice detail/aggregate, product comparison/price-history and calculate tools are also not implemented.

The standalone n8n transport supports POST JSON and multipart upload (`file`, `request_id`, `user_id`, `business_id`, `source`, optional `purchase_order_id`, optional `workflow_token`), a configurable timeout, `X-Webhook-Secret`, bounded response bodies, and redirect rejection. The separate token helper signs purpose- and business-scoped claims, but is not connected to any handler yet. The demo upload handler uses the transport without authentication or tenant isolation and is for local testing only.

An eventual n8n tool should send `X-Internal-API-Key` and a short-lived, server-issued workflow token over TLS. The server must derive business scope from the validated token, validate a strict allowlist of queries, impose timeouts and limits, and never accept arbitrary MongoDB commands. No sample tool configuration is provided as working until those endpoints exist.

## Currently usable demo API

```sh
curl http://localhost:8080/api/health
curl http://localhost:8080/api/invoices
curl -X POST http://localhost:8080/api/chat -H 'Content-Type: application/json' -d '{"message":"Show my invoices"}'
curl -X POST http://localhost:8080/api/reports/generate -H 'Content-Type: application/json' -d '{"type":"Monthly expense report","date_from":"2026-01-01","date_to":"2026-12-31"}'
```

Demo answers are synthetic and no data survives server restart. `DEMO_MODE=false` intentionally returns HTTP 503 for data operations. See [README.md](README.md) for deployment and limitations.
