<div align="center">

# Agentic Commerce

### A multi-shop marketplace with an AI shopping agent and a scoped payment provider.

<p>
  <img alt="Go 1.26.5" src="https://img.shields.io/badge/Go-1.26.5-00ADD8?logo=go&logoColor=white">
  <img alt="React and TypeScript" src="https://img.shields.io/badge/React-TypeScript-3178C6?logo=typescript&logoColor=white">
  <img alt="PostgreSQL 17" src="https://img.shields.io/badge/PostgreSQL-17-4169E1?logo=postgresql&logoColor=white">
  <img alt="Redis 7" src="https://img.shields.io/badge/Redis-7-DC382D?logo=redis&logoColor=white">
  <img alt="Docker Compose" src="https://img.shields.io/badge/Docker-Compose-2496ED?logo=docker&logoColor=white">
  <img alt="MIT License" src="https://img.shields.io/badge/License-MIT-green.svg">
</p>

</div>

## Table of contents

- [Overview](#overview)
- [Quickstart](#quickstart)
- [Features](#features)
- [Architecture](#architecture)
- [Technology](#technology)
- [Run locally](#run-locally)
- [Configure the Agent](#configure-the-agent)
- [Testing](#testing)
- [Security](#security)
- [Current Scope](#current-scope)
- [Future Improvements](#future-improvements)
- [API overview](#api-overview)
- [Repository layout](#repository-layout)
- [License](#license)

## Overview

Agentic Commerce lets an AI shopping agent compare products across shops and make purchases or schedules. The agent can spend money only through a short-lived payment token with explicit per-payment and total-spend caps; an administrator can revoke the token at any time. The Payment Provider enforces those limits on every payment.

The platform is made of three applications:

| Application | Responsibility |
| --- | --- |
| **Ecommerce** | Shops, products, inventory, orders, and the storefront/admin UI |
| **Payment Provider** | Short-lived agent payment tokens, spending limits, token revocation, and scheduled payment execution |
| **Agent** | Natural-language product search and comparison, checkout, schedules, and purchase memory |

The Agent searches and compares products, then purchases or schedules orders when asked. The Provider checks each payment against the token’s currency, per-payment limit, total limit, expiry, and revocation state.

## Quickstart

For natural-language Agent requests, create `.env` from `.env.example` and set `OPENAI_API_KEY`. The other local defaults are ready to use.

Start the apps and databases from the repository root:

```sh
docker compose up -d --build
```

1. **Create a shop and product.** Open the [Ecommerce app](http://localhost:5173), choose **Manage**, and enter `local-ecommerce-admin-key`. Create a shop, then add a product to it. For example, add an `Everyday Chef Pan` for `39.00 USD` with some stock.
2. **Give the Agent capped payment access.** Open the [Payment Provider console](http://localhost:5175), enter `local-payment-admin-key`, and issue a token for Agent UUID `11111111-1111-4111-8111-111111111111`. Choose USD, a `$100` total limit, a `$50` per-payment limit, and a one-hour lifetime. Copy the bearer token when it appears; it is shown once.
3. **Connect the Agent and buy.** Open the [Agent workspace](http://localhost:5174), enter `local-agent-api-key`, and paste the token under **Agent access**. Ask it: `Buy one Everyday Chef Pan from <your shop name> for up to $50.` The Agent finds the product and purchases it within the token limits. Check the confirmation and purchase history; the product stock should decrease by one.

The first token payment is limited to `$50`, and all payments using that token share the `$100` total budget. You can inspect or revoke the token in the Payment Provider console.

## Features

- Multiple shops with product listings and editable inventory.
- Natural-language product search and product comparison through the OpenAI Responses API.
- History-aware requests can list recent purchases by product and recency.
- Explicit “buy the best one” requests compare available options before purchase.
- Short-lived payment tokens with currency, total-spend, and per-payment limits.
- Token listing and revocation through the Payment Provider console.
- Provider-side scheduled payments that continue after the Agent tab closes.
- Schedule cancellation restores reserved product stock and token budget.
- Revoking a token cancels its future scheduled payments.
- Purchase history and scheduled-payment lists with chronological ordering.
- Docker Compose setup for all APIs, frontends, PostgreSQL, and Redis.

## Architecture

```mermaid
flowchart LR
    Shopper[Shopper] --> StoreUI[Ecommerce UI]
    Shopper --> AgentUI[Agent UI]
    Admin[Provider admin] --> ProviderUI[Payment Provider UI]

    StoreUI --> Ecommerce[Ecommerce API]
    AgentUI --> Agent[Agent API]
    ProviderUI --> Provider[Payment Provider API]

    Agent -->|catalog and order requests| Ecommerce
    Agent -->|token-authorized payments and schedules| Provider
    Provider -->|confirm, cancel, or fail order| Ecommerce

    Ecommerce --> EcommerceDB[(PostgreSQL: ecommerce)]
    Agent --> AgentDB[(PostgreSQL: agent history)]
    Provider --> ProviderDB[(PostgreSQL: payments and tokens)]
    Provider --> Redis[(Redis: token and spend checks)]
    Agent -. natural-language parsing and comparison .-> OpenAI[OpenAI Responses API]
```

### Purchase request flow

```mermaid
sequenceDiagram
    participant Shopper
    participant UI
    participant Agent
    participant OpenAI
    participant Ecommerce
    participant Provider
    participant Redis
    participant HistoryDB

    Shopper->>UI: Enter a purchase request
    UI->>Agent: Send purchase, credentials, and Idempotency-Key
    Agent->>OpenAI: Parse products, quantities, and limits
    OpenAI-->>Agent: Return purchase criteria
    Agent->>Ecommerce: Search catalog
    Ecommerce-->>Agent: Matching products and stock
    Agent->>Ecommerce: Create or reuse order for the key
    Ecommerce-->>Agent: Return order and reserve stock
    Agent->>Provider: Pay with short-lived token and same key
    Provider->>Ecommerce: Verify order and amount
    Ecommerce-->>Provider: Confirm order is awaiting payment
    Provider->>Redis: Check limits and reserve spend once for the key

    alt Token is valid and within its limits
        Redis-->>Provider: Authorize payment
        Provider->>Ecommerce: Confirm payment
        Ecommerce-->>Provider: Mark order paid
        Provider-->>Agent: Payment succeeded
        Agent->>HistoryDB: Save completed purchase
        HistoryDB-->>Agent: Confirm history saved
        Agent-->>UI: Return receipt
        UI-->>Shopper: Show completed purchase
    else Token is invalid or over limit
        Redis-->>Provider: Reject payment
        Provider-->>Agent: Return payment error
        Agent->>Ecommerce: Fail order payment
        Ecommerce-->>Agent: Release reserved stock
        Agent-->>UI: Return payment error
        UI-->>Shopper: Show failure reason
    end

    opt Retry the same purchase with the same key
        UI->>Agent: Retry purchase with the same Idempotency-Key
        Agent->>Ecommerce: Return the existing order
        Agent->>Provider: Retry payment with the same key
        Provider-->>Agent: Return the existing payment
    end
    opt Reuse the key with changed purchase details
        Agent-->>UI: Reject the request with 409 Conflict
    end
```

### Scheduled payment lifecycle

```mermaid
flowchart TD
    A[User asks Agent to schedule a purchase] --> B[Agent creates an Ecommerce order]
    B --> C[Stock is reserved]
    C --> D[Payment Provider stores the schedule]
    D --> E[Provider reserves token budget in Redis]
    E --> F[At the due time, Provider checks token and claims schedule]
    F --> G{Token is usable?}
    G -->|Yes| H[Provider confirms payment with Ecommerce]
    H --> I[Order is paid and token spend is finalized]
    G -->|No| J[Provider cancels the Ecommerce order]
    K[User cancels before processing] --> J
    J --> L[Stock and token budget are released]
```

The schedule lives in the Payment Provider, so the browser tab may close after it is created. If a schedule is cancelled or its token is revoked before processing, the Provider asks Ecommerce to cancel the pending order and release stock. It also releases the token’s reserved budget. A payment that has already entered processing can complete.

## Technology

| Area | Technology |
| --- | --- |
| Backend services | Go, Gin |
| Web apps | React, TypeScript, Vite |
| Data | PostgreSQL, Redis |
| Local environment | Docker Compose |
| Natural-language interface | OpenAI Responses API |
| Tests | Go unit tests and cross-service API E2E tests |

## Run locally

### Requirements

- Docker Desktop or Docker Engine with the Compose plugin
- Go 1.26.5 or newer for running tests outside the containers
- Node.js 22 or newer only if running a frontend outside Docker

Start the complete stack from the repository root:

```sh
docker compose up --build
```

Compose builds and starts PostgreSQL, Redis, the three Go APIs, and the three React frontends. On the first run it downloads dependencies and creates the application databases.

| Application | URL |
| --- | --- |
| Ecommerce storefront and shop management | [http://localhost:5173](http://localhost:5173) |
| Agent workspace | [http://localhost:5174](http://localhost:5174) |
| Payment Provider console | [http://localhost:5175](http://localhost:5175) |

| API | Health endpoint |
| --- | --- |
| Ecommerce | [http://localhost:8080/health](http://localhost:8080/health) |
| Payment Provider | [http://localhost:8081/health](http://localhost:8081/health) |
| Agent | [http://localhost:8082/health](http://localhost:8082/health) |

To stop the stack:

```sh
docker compose down
```

PostgreSQL data remains in the Compose volume. To also delete the local database volume, run `docker compose down -v`.

## Configure the Agent

The default local keys and Agent identity are:

| Setting | Local value |
| --- | --- |
| Ecommerce admin key | `local-ecommerce-admin-key` |
| Agent API key | `local-agent-api-key` |
| Payment Provider admin key | `local-payment-admin-key` |
| Agent UUID | `11111111-1111-4111-8111-111111111111` |

These defaults are for local development. Copy `.env.example` to `.env` to customize the Compose environment. Do not expose the local keys or default database password to an untrusted network.

### Issue a payment token

1. Open the [Payment Provider console](http://localhost:5175) and enter `local-payment-admin-key`.
2. Issue a token for Agent UUID `11111111-1111-4111-8111-111111111111`.
3. Choose the currency, total limit, per-payment limit, and expiry.
4. Copy the bearer token when it is shown. The secret is only shown once.
5. Open the [Agent workspace](http://localhost:5174), enter `local-agent-api-key`, and paste the token under **Agent access**.

The Agent UI keeps these credentials in the current browser tab. No container restart is needed when you replace a token. Revoked or expired tokens cannot authorize new payments.

### Prompt examples

With `OPENAI_API_KEY` configured and the Agent API key entered, try prompts like these:

A fresh Agent history gets eight clearly marked sample purchases: five pans and three coffee grinders. They make the history prompts work before the first real purchase. Existing purchase history is left alone. Sample entries are not completed payments; purchase and schedule prompts still need a valid Payment Provider token.

- **Find products:** `Find a handmade ceramic lamp under $80 that's in stock.`
- **Search a shop:** `Find coffee beans from Northside Roasters.`
- **Set quantity and budgets:** `Find 2 desk lamps under $30 each, with a total budget of $50.`
- **Compare similar products:** `Compare the pans and recommend the best one.`
- **Compare across categories:** `Compare a cast-iron pan and a stainless-steel pan.`
- **Buy a product:** `Buy 2 coffee grinders from Northside Roasters for up to $100 total.`
- **Compare and buy:** `Compare the pans and buy the best one for under $100.`
- **Schedule a purchase:** `Schedule one coffee grinder for tomorrow at 7 PM.`
- **List past purchases:** `List the last 5 pans I bought.`
- **Filter purchase history:** `Show me the last 3 coffee grinders I purchased.`
- **Use history as a reference:** `Find a pan like the one I bought last time.`
- **Use a familiar item for a purchase:** `Buy the same pan I bought last time.`

Search, comparison, and purchase-history requests need the Agent API key. Purchase and schedule requests also need a valid Payment Provider token within its limits. Listing requests return up to the requested number of recent matching purchases, including their purchase dates.

Purchase API calls use a UUID `Idempotency-Key` header. Reuse the same key when retrying the same purchase after a timeout or lost response; the Agent, Ecommerce, and Payment Provider return the original order and payment instead of reserving stock or token budget twice. Use a new key for a new purchase. Reusing a key with different purchase details returns `409 Conflict`. The Agent frontend creates a key for each purchase action.

### Enable natural-language requests

Set `OPENAI_API_KEY` in `.env` and recreate the Agent service:

```sh
docker compose up -d --build agent
```

The catalog, checkout APIs, and explicit product-ID E2E tests do not require an OpenAI key. Natural-language parsing and AI comparison do.

## Testing

Run unit and package tests for all three services:

```sh
go -C tools/test-runner run .
```

The Agent parser tests use a local fake Responses API and do not make network calls.

For the cross-service E2E journey, run the test runner with its E2E option:

```sh
go -C tools/test-runner run . -e2e
```

The `-e2e` option builds and starts the required Compose services with the E2E profile before running the test journey. When the run finishes, the runner removes the E2E-only Agent container and its test data from PostgreSQL and Redis. Docker Desktop or another Docker Compose runtime must already be running. If a run is interrupted, `go -C tools/test-runner run . -e2e-cleanup` performs the same cleanup.

The E2E journey creates a uniquely named shop and product in the configured local databases. It exercises idempotent purchase retries, verifies token budget is charged once, and checks that changed purchase or payment details under the same key are rejected. It also covers purchase and history ordering; insufficient stock; per-payment, total-budget, currency, and concurrent-spend limits; scheduled-payment limits and ordering; schedule cancellation and repeated cancellation; inventory and token-budget release; and purchase/schedule attempts after token revocation.

The E2E journey uses a dedicated Agent service at `http://localhost:8083`, with Agent ID `22222222-2222-4222-8222-222222222222` and API key `local-agent-e2e-api-key` by default. Its identity must differ from the main `AGENT_ID`; the test runner checks this before starting. Set `E2E_AGENT_ID` and `E2E_AGENT_API_KEY` in the environment or repository `.env` to customize the test identity; these values must match the `agent-e2e` Compose service configuration. The test still reads `ECOMMERCE_ADMIN_KEY`, `ECOMMERCE_AGENT_SERVICE_KEY`, and `PAYMENT_ADMIN_KEY` from `.env`. Use `E2E_ECOMMERCE_URL`, `E2E_PAYMENT_PROVIDER_URL`, and `E2E_AGENT_URL` to override local API addresses.

Cleanup removes E2E shops, products, linked orders, Agent purchase history, payments, issued token records, and their Redis keys, including purchase idempotency and scheduled-payment reservation keys. It leaves the main Agent and other services running. E2E catalog and payment data therefore do not remain visible after a completed run.

## Security

- Agent payment tokens are generated from 256 bits of randomness. The bearer secret is shown once; the Provider stores its SHA-256 hash in PostgreSQL and Redis.
- Tokens expire after 1–60 minutes and carry a currency, total-spend ceiling, and per-payment ceiling.
- Redis checks and reserves spend atomically, including when requests arrive concurrently.
- Revoking a token removes its Redis authorization, records the revocation, and cancels its unprocessed scheduled payments.
- Admin and service API keys are compared with constant-time checks. Payment requests require a bearer token.
- The OpenAI API key is configured server-side and is not sent to the browser.

The default keys are for local development only. The Compose stack serves HTTP on local ports and does not provide production identity management, TLS termination, secret storage, or rate limiting. Do not expose it to an untrusted network with the default settings.

## Current Scope

- One configured Agent identity is used by the local stack; this is not a multi-user account system.
- The Payment Provider enforces authorization and simulates payment confirmation. It does not connect to a card processor, move real money, or provide merchant settlement.
- Orders reserve inventory when created. The Provider confirms or cancels the order when payment succeeds, fails, is revoked, or is cancelled.
- Natural-language parsing and comparison need an OpenAI API key. Catalog, explicit checkout, and automated tests can run without one.
- Docker Compose is a local development environment. The APIs share one PostgreSQL server with separate databases, plus one Redis service.

## Future Improvements

- Add user and merchant identities, per-user Agent authorization, and a production secret manager with key rotation.
- Add HTTPS deployment guidance, request rate limits, security audit events, and operational metrics/traces.
- Add an adapter for a real payment processor with idempotency keys, reconciliation, refunds, and settlement workflows.
- Add fulfillment, shipping, tax, returns, and merchant order-management flows.
- Add browser-driven UI E2E tests and CI workflows alongside the existing API E2E journey.
- Evaluate natural-language parsing and product recommendations with a maintained test set.

## API overview

| App | Method | Endpoint | Purpose |
| --- | --- | --- | --- |
| Ecommerce | `GET` | `/api/v1/shops`, `/api/v1/products` | Browse shops and search products |
| Ecommerce | `POST` | `/api/v1/shops`, `/api/v1/products` | Admin catalog management |
| Ecommerce | `POST` | `/api/v1/orders` | Create an order and reserve stock |
| Ecommerce | `GET` | `/api/v1/order-tracking/:id` | Public order tracking by UUID; omits internal payment and catalog IDs |
| Ecommerce | `GET` | `/api/v1/orders/:id` | Agent order lookup; requires the Agent service key |
| Agent | `POST` | `/api/v1/search` | Parse and run a natural-language catalog request |
| Agent | `POST` | `/api/v1/purchases` | Create and pay for an order |
| Agent | `POST` | `/api/v1/scheduled-purchases` | Create a provider-side scheduled payment |
| Agent | `GET`, `DELETE` | `/api/v1/scheduled-purchases` | List or cancel schedules |
| Agent | `GET` | `/api/v1/purchase-history` | Read the configured Agent’s purchase history |
| Payment Provider | `POST`, `GET`, `DELETE` | `/api/v1/agent-tokens` | Administer short-lived Agent tokens |
| Payment Provider | `POST` | `/api/v1/payments`, `/api/v1/scheduled-payments` | Authorize a payment or schedule with a bearer token |

Ecommerce and Payment Provider administration routes require their configured admin-key headers. Customer-facing order tracking is public and uses the hard-to-guess order UUID as its lookup capability; its response omits internal payment and catalog IDs. Agent order lookups and other service-to-service routes require service keys. Every Agent search or comparison request, purchase, schedule, and purchase-history request requires `X-Agent-API-Key`. Payment creation requires `Authorization: Bearer <agent-token>`; the payment token is checked when a purchase or schedule is submitted, not for ordinary search or comparison.

## Repository layout

```text
.
├── apps/
│   ├── agent/                 # Agent API and React workspace
│   ├── ecommerce/             # Catalog/order API and storefront
│   └── payment-provider/      # Token/payment API and admin console
├── infra/
│   └── postgres/init/         # Creates the Agent and Provider databases
├── tests/e2e/                 # Cross-service API journey
├── tools/test-runner/         # Cross-platform Go test runner
├── compose.yaml
├── LICENSE
└── README.md
```

## License

This project is licensed under the [MIT License](LICENSE).
