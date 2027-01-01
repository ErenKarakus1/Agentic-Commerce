# Agentic Commerce

An MVP split into an ecommerce app, a Payment Provider, and an Agent. The repository includes a local Docker Compose stack for running all three services and their React frontends together.

## Run locally

Install Docker Desktop with Compose, then from the repository root:

```sh
docker compose up --build
```

Compose starts PostgreSQL, Redis, the three Go APIs, and the three frontends. The APIs run migrations on startup. First build downloads the Go and npm dependencies.

| App | URL |
| --- | --- |
| Ecommerce storefront and shop management | http://localhost:5173 |
| Agent workspace | http://localhost:5174 |
| Payment Provider console | http://localhost:5175 |

The API health endpoints are at `http://localhost:8080/health`, `http://localhost:8081/health`, and `http://localhost:8082/health`.

The stack has local development keys as defaults. To override them, copy `.env.example` to `.env` before starting Compose. These example keys and the default PostgreSQL password are for local development only; change them before exposing the stack to other machines.

## Tests

Run the Go unit and package tests for all three services:

```sh
go -C tools/test-runner run .
```

The Agent parser tests use a local fake Responses API, so they do not need an OpenAI key or network access. The end-to-end API journey exercises Ecommerce, Payment Provider, and Agent together. It creates a uniquely named shop and product in the configured local databases, so the stack must be running first:

```sh
docker compose up -d --build
go -C tools/test-runner run . -e2e
```

The E2E test checks successful purchases and history ordering; insufficient stock, per-payment and total limits, currency mismatch, and concurrent purchases against one remaining budget; schedule ordering, amounts above the per-payment cap, schedules beyond remaining token budget, cancellation and repeat cancellation; stock and budget release; and rejected purchase/schedule attempts with revoked tokens. It uses the local Compose keys by default. For customized keys or ports, set `E2E_ECOMMERCE_URL`, `E2E_PAYMENT_PROVIDER_URL`, `E2E_AGENT_URL`, `E2E_ECOMMERCE_ADMIN_KEY`, `E2E_ECOMMERCE_AGENT_SERVICE_KEY`, `E2E_PAYMENT_ADMIN_KEY`, `E2E_AGENT_API_KEY`, and `E2E_AGENT_ID` in the shell before running it.

## Connect the Agent to payments

The Agent identity UUID in the default Compose configuration is `11111111-1111-4111-8111-111111111111`. The Payment Provider only issues a payment token; it shows the bearer secret once.

1. Open the Payment Provider console at http://localhost:5175.
2. Enter `local-payment-admin-key` as the admin key.
3. Issue a token for the Agent UUID above, with the currency, total limit, per-payment limit, and expiry you want.
4. Open the Agent workspace at http://localhost:5174, enter `local-agent-api-key`, and paste the copied bearer token into **Payment Provider token** under Agent access.

The Agent frontend keeps these credentials in the current browser tab and sends them only with requests that need them. No Agent restart is needed. When the token expires or is revoked, issue a replacement and paste it into the same field. The Agent API key for the workspace is `local-agent-api-key`. To enable natural-language search and comparison, set `OPENAI_API_KEY` in `.env` and recreate the Agent container.

In the Agent workspace, requests to “find” or “compare” show matches for review. An explicit request such as “buy the best ceramic mug under $40” searches, compares the matches, and completes one purchase within the Agent token limits. A request such as “schedule one for tomorrow at 6 PM” creates a provider-side scheduled payment; include a clear future date and time. Payment authorization still comes from the configured short-lived token and its limits.

The ecommerce management key is `local-ecommerce-admin-key`; enter it in the Manage area of the storefront to create or edit shops and products.

## Services and ports

| Service | Port | Data |
| --- | ---: | --- |
| Ecommerce API | 8080 | PostgreSQL `ecommerce` database |
| Payment Provider API | 8081 | PostgreSQL `payment_provider` database and Redis |
| Agent API | 8082 | PostgreSQL `agent` database |
| Ecommerce frontend | 5173 | React / Vite preview |
| Agent frontend | 5174 | React / Vite preview |
| Payment Provider frontend | 5175 | React / Vite preview |
| PostgreSQL | 5432 | Persistent Compose volume |
| Redis | 6379 | Token and spend enforcement |

Stop the stack with `docker compose down`. PostgreSQL data stays in the Compose volume; `docker compose down -v` also removes that data.

## Build the frontends without Docker

Each frontend can run independently with Node.js 22 or newer. From its directory:

```sh
npm ci
npm run dev
```

The local Vite proxy sends API calls to the corresponding Go APIs on ports 8080, 8081, and 8082.
