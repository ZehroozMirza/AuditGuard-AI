# AuditGuard AI

**Build Smarter Ecosystems · Industries** | [Source repository](https://github.com/ZehroozMirza/AuditGuard-AI) | Public deployment: not provided

A purchasing manager who receives invoices as photos or PDFs needs to know who billed the business, how much was billed, and which records need review. AuditGuard turns a document into a saved invoice and audit report. Its dashboard reads the same MongoDB records as the inbox, so a successful import contributes to supplier and monthly totals without manually re-entering the figures.

## From document to report

1. **Upload** a PDF, JPEG, PNG or WebP. Go checks actual content, bounds upload size and image dimensions, and checks the document hash in the workspace. Re-importing identical bytes links to the existing report; a different document with the same supplier invoice number is retained.
2. **Extract** through your independently managed n8n workflow. Go sends multipart data and `X-Webhook-Secret`, verifies the echoed request ID, normalizes dates and currency-prefixed amounts, and validates the returned invoice. Each file in a batch has its own result.
3. **Save** the extracted invoice, items, financials, audit notes and request metadata in MongoDB. Amounts use Decimal128. The original file is not retained. A failed extraction or unconfirmed write never produces a success receipt.
4. **Review** the report from the upload receipt or **Invoice inbox**. Review flags and model-generated observations are not proof of fraud. Check the result against the source document.
5. **Explore** invoice value by month (latest 12 recorded months) and top five suppliers per currency. Recorded tax and explicitly identified GST components are shown separately. Unknown tax is not assumed to be zero, and different currencies are never combined. An empty database shows an empty dashboard.

## Run locally

Requirements: Go compatible with `go.mod`, MongoDB 7+ and an n8n invoice workflow. HTML/CSS/vanilla JavaScript serve the interface; Go handles file validation, integrations, authorization and deterministic MongoDB aggregation. No model runs inside Go.

```sh
cp -n .env.example .env
# Set the values below in .env, then:
go run .
```

Open **http://localhost:8080**. The browser prompts for `WORKSPACE_USER` and `WORKSPACE_PASSWORD`. Each deployment serves **one business workspace**, with its scope fixed on the server. Set `WORKSPACE_ID` once; changing it selects a different set of records. `.env` is loaded at startup, and process environment settings take precedence. Restart after edits.

| Setting | Live workspace |
|---|---|
| `DEMO_MODE` | `false` (default); no synthetic records are loaded. |
| `WORKSPACE_USER`, `WORKSPACE_PASSWORD` | Private workspace login. Choose a strong unique password. Keep these separate from webhook credentials. |
| `WORKSPACE_ID` | Stable business identifier (default `owner`). |
| `MONGODB_URI`, `MONGODB_DATABASE` | Reachable MongoDB and database (default `auditguard`); allow reads, inserts and index creation on `invoices`. |
| `N8N_INVOICE_ANALYSIS_WEBHOOK`, `N8N_WEBHOOK_SECRET` | Invoice webhook URL and matching header credential. Use an **active production webhook** for ongoing uploads; a test webhook needs a listening test execution. |
| `N8N_TIMEOUT_SECONDS`, `MAX_UPLOAD_MB`, `PORT` | Defaults: 300 seconds, 20 MB per multipart request, port 8080. |

Use HTTPS for remote browser access and webhook traffic. n8n can call **a private AI API or self-hosted Ollama**; provider credentials and model configuration stay in n8n. This is an option, not a guarantee of private inference: the workflow determines where invoice content goes.

## Docker / Coolify

The multi-stage Dockerfile supports ARM64 and AMD64. `docker compose up --build` starts the app and a MongoDB 7 instance with a persistent volume; only the app has a published port. For local Compose use `MONGODB_URI=mongodb://mongo:27017` rather than `localhost`. For remote hosting set secrets in Coolify, use authenticated private MongoDB and terminate TLS before the app. The sample Compose database lacks database authentication and is intended for local development. n8n and Ollama are managed separately.

## Verification

```sh
go test -race ./...
go vet ./...
node --check static/workspace.js
# Optional: configured, reachable MongoDB required. Uses an isolated test workspace
# and a local mock n8n endpoint, not the configured AI provider.
TEST_LIVE_MONGO=1 go test -run TestLiveWorkspaceRoundTrip -count=1 .
```

The integration test posts a document through the live upload handler, checks the saved report, repeats the upload, reads the inbox and checks a dashboard aggregation. Other tests cover malformed inputs, request correlation, precise monetary parsing and webhook transport. See [integration guide](INTEGRATION.md) for endpoint details.

## Scope and limitations

Live features are upload, persistence, invoice reports and financial charts. Browser Basic authentication is a shared-owner login, not a multi-user identity system. Live Gmail import, AI chat and internal AI database tools are not implemented. Optional `DEMO_MODE=true` runs the earlier, isolated synthetic preview; data from earlier demo uploads was never persisted and must be re-uploaded to enter the live inbox. No public deployment or production load benchmark is claimed.
