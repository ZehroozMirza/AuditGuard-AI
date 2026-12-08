# AuditGuard AI

### Turn every invoice into business intelligence.

**Hack2skill · Build Smarter Ecosystems · Vertical: Industries**

AuditGuard AI is an invoice-intelligence prototype for small and medium businesses. It explores how a business can move from scattered invoice documents to a clearer view of spending, supplier activity and potential discrepancies—without manually retyping every invoice.

> **Submission status:** This is a demo prototype, not a production-ready application. The dashboard uses explicitly labelled synthetic data. Optional local n8n invoice extraction is implemented, but MongoDB invoice persistence, authentication, business isolation, and live dashboard analytics are not. **Public deployment URL: not deployed / not provided.** A publicly deployed and tested application is still required by the challenge.

---

## The problem

Businesses receive invoices as PDFs and photographs from many suppliers. Manually reviewing them takes time, makes spending hard to analyse, and can leave duplicate charges, calculation discrepancies, and supplier price changes unnoticed. Smaller teams may not have a dedicated finance or audit system to turn these documents into usable information.

### Who is it for?

- **Primary persona:** an SME owner or finance manager who receives recurring supplier invoices and wants a quick, understandable overview of expenditure.
- **Secondary users:** operations staff who collect invoices and accountants who review flagged items.
- **Chosen vertical:** **Industries**—business workflow automation, financial visibility and decision support.

## Proposed solution

A lightweight web application that demonstrates an invoice inbox, financial dashboard, supplier summaries and an audit-review workflow. An optional server-side n8n integration accepts invoice images or PDFs and displays a validated extraction result. The longer-term goal is to make authorised invoice records searchable for business analysis and an AI assistant.

The interface is designed to make an important distinction: **an alert is a reason for human review, not evidence of fraud.** AI-extracted values can be wrong and must be checked against the original document.

## What works today

| Capability | Current behaviour |
|---|---|
| Dashboard and invoice inbox | Interactive synthetic dataset: 18 invoices, five suppliers, search, filters, details and deletion. State is in memory and resets on restart. |
| Upload | Validates PDF, JPEG, PNG and WebP file content; images are decoded and size-limited. Drag-and-drop and multiple-file validation are supported. |
| Optional n8n extraction | When explicitly enabled, sends each selected file from Go to a configured n8n invoice webhook and displays the validated response. The result is **not saved**. |
| Supplier and audit views | Summaries and example alerts from the synthetic dataset. They are not proof of overcharging or fraud. |
| Reports | A downloadable synthetic Markdown summary with report-type and date-range selection. |
| AI assistant | A clearly labelled, fixed demo response; it is **not connected to live AI or stored invoice records**. |
| Health | Reports backend/demo status; n8n and AI connectivity are not actively verified. |

**Not implemented:** persistent MongoDB invoices, login and sessions, business isolation, live-mode APIs, email import, protected n8n agent retrieval tools, durable chat, genuine duplicate detection, verified financial audits, and live reporting. Live data routes deliberately return HTTP 503 rather than exposing private data without authorisation. Do not use this prototype for real financial decisions or confidential invoices.

## How it works

### Demo workflow

1. Open the dashboard and explore the labelled synthetic invoice records.
2. Search the inbox, view invoice details, or review the example audit alerts.
3. Upload a supported file. By default, the backend validates it without sending or saving it.
4. With the optional n8n integration enabled, the Go backend sends the document to the configured webhook and displays a validated response. Processing failures are shown instead of silently substituting mock AI results.

### Optional extraction architecture

```text
Browser → Go upload handler → configured n8n webhook → AI workflow
        ← validated invoice response ← n8n
```

The n8n workflow is independently managed and is not installed by this project. The Go adapter uses `X-Webhook-Secret`, a configurable timeout, bounded responses and redirect rejection. The parser accepts the documented canonical invoice schema and an alternative n8n/Gemini-style invoice response. It checks request correlation, normalises supported dates and currency-formatted amounts, and validates monetary values with MongoDB Decimal128. It does not infer missing GST or convert currencies.

**Important:** The extraction result is displayed only; it does not update the synthetic dashboard or persist to MongoDB. Protected workflow-token and invoice-validation helpers exist as tested building blocks but are not yet wired into a complete multi-tenant application. See [webhook contracts](workflows/WEBHOOK_CONTRACTS.md) and [integration notes](INTEGRATION.md).

## Technology stack

| Layer | Technology |
|---|---|
| Interface | HTML5, CSS3, vanilla JavaScript |
| Application server | Go, standard HTTP library |
| AI workflow integration | Configurable n8n webhooks; no AI model runs inside Go |
| Database | MongoDB Go driver and deployment configuration; invoice persistence is not yet implemented |
| Deployment | Multi-stage Dockerfile, Docker Compose; suitable as a starting point for Coolify |
| Testing | Go tests and local mock HTTP webhook servers |

No React, Next.js, Firebase or Supabase is used.

## Run locally

**Requirements:** Go 1.27 or later. Demo mode needs no MongoDB, n8n or AI provider.

```sh
git clone https://github.com/ZehroozMirza/AuditGuard-AI.git
cd AuditGuard-AI
cp -n .env.example .env
go run .
```

Open **http://localhost:8080** and select **Launch dashboard**. The application loads `.env` at startup; already-exported environment variables take precedence. Restart after changing configuration. Do not commit `.env`.

### Optional: connect an n8n invoice workflow

For **local testing only**, set the following in `.env`:

```env
DEMO_MODE=true
DEMO_N8N_INVOICE_ENABLED=true
N8N_INVOICE_ANALYSIS_WEBHOOK=https://your-n8n-host.example/webhook/invoice-analysis
N8N_WEBHOOK_SECRET=your-webhook-secret
N8N_TIMEOUT_SECONDS=300
```

Restart with `go run .`, open **Upload invoice**, and choose **Analyse with n8n**. This sends the selected document to your configured workflow. Do not enable it on a public instance: demo mode does not have user authentication or tenant isolation. Only send documents to a workflow and AI provider you are authorised to use. Use HTTPS; plain HTTP can expose invoices and webhook secrets.

The webhook must accept multipart form data and echo `request_id` in its JSON response. Full fields and sample response formats are documented in [workflows/WEBHOOK_CONTRACTS.md](workflows/WEBHOOK_CONTRACTS.md). A ticket-processing workflow is not automatically compatible with the invoice contract. `N8N_API_KEY`, if used for n8n management elsewhere, is **not** the same as webhook authentication.

### Private AI and data privacy

The intended architecture lets an independently configured n8n workflow use a **private or self-hosted inference service**, such as an Ollama instance, instead of a third-party AI API. A private AI API or a third-party provider can also be selected within n8n if explicitly authorised. Provider credentials stay inside n8n, not browser code. This is a deployment option—not a claim that private inference is currently configured or tested. Privacy depends on the workflow, network, provider, access controls and retention settings; self-hosting alone does not guarantee security.

## Docker and Coolify

```sh
cp -n .env.example .env
docker compose up --build
```

Open http://localhost:8080. Compose starts the app and a MongoDB container with a persistent volume on a private Docker network; demo mode does not use that database. The MongoDB service in the example has **no database authentication** and is for local development only. Do not deploy this configuration with real data. No n8n or Ollama service is installed or modified.

The multi-stage Dockerfile supports `linux/amd64` and `linux/arm64` builds. Coolify can build the Dockerfile or Compose file with environment variables configured in its UI. **No public deployment has been performed or tested.** Before deployment, implement authentication, business isolation, secure database credentials, HTTPS, proper secret management and rate limits; expose only the application, not MongoDB. Public demo deployment is not a substitute for production security.

## Testing and evidence

```sh
go test ./...
go test -race ./...
go vet ./...
node --check static/app.js
```

The test suite covers demo endpoints, invalid uploads, n8n multipart/JSON requests using local mock servers, response-size and redirect handling, workflow-token helpers, and invoice parsing/Decimal128 validation. A mock-webhook test exercises the Gemini-style invoice response through the upload route. These tests do **not** demonstrate a real n8n connection, MongoDB persistence, tenant isolation or deployed reliability.

See [INTEGRATION.md](INTEGRATION.md) for configuration and demo API examples. An importable [Postman collection](AuditGuard.postman_collection.json) covers demo endpoints.

## Assumptions and limitations

- The demo is shared in memory across visitors and resets at restart; use synthetic data only.
- AI output and invoice text are untrusted; workflow responses need validation and human review.
- Demo monetary summaries use floating-point arithmetic and are not accounting records. Future persistent financial values must use Decimal128 or integer minor units and keep currencies separate.
- The example workflow can return VAT; VAT must not be relabelled as Indian GST. No foreign-exchange conversion is performed.
- Email connection, real AI availability, and private inference are not claimed without an actual configured and tested integration.
- The project has not been independently security-audited, deployed publicly or tested against production workloads.

## Hackathon submission checklist

- [x] **Industries** vertical, problem, target users, approach and stack documented.
- [x] Synthetic demo, source code, setup instructions and test commands included.
- [ ] Complete and secure end-to-end invoice storage and analysis.
- [ ] Deploy and test a working public application; add its actual URL above.
- [ ] Confirm public repository, single branch, size under 10 MB and absence of secrets before submission.
- [ ] Submit on the H2S portal before the organiser’s deadline.

**Repository:** https://github.com/ZehroozMirza/AuditGuard-AI

**Live application:** Not yet deployed.
