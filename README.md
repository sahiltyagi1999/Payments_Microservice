# Payments Microservice

A production-ready payments microservice built with Go, Gin, PostgreSQL, and Razorpay. Handles order creation, payment verification, webhook processing, and payment status tracking.

---

## Table of Contents

- [What This Service Does](#what-this-service-does)
- [Why Go?](#why-go)
- [Why PostgreSQL?](#why-postgresql)
- [Why Razorpay?](#why-razorpay)
- [What is a Webhook and Why Use It?](#what-is-a-webhook-and-why-use-it)
- [Project Structure](#project-structure)
- [Payment Flow — End to End](#payment-flow--end-to-end)
- [Getting Started](#getting-started)
- [Environment Variables — Where to Get Each One](#environment-variables--where-to-get-each-one)
- [API Reference with cURL](#api-reference-with-curl)
- [Database Schema](#database-schema)
- [Testing the Demo UI](#testing-the-demo-ui)
- [Moving to Production](#moving-to-production)

---

## What This Service Does

This is a **backend-only** microservice. It has no UI of its own. It exposes HTTP APIs that any frontend (React, Next.js, mobile app) or backend service (Node.js, Java, Python) can call.

**It handles:**
- Creating a payment order via Razorpay
- Verifying that a payment actually happened (cryptographic signature check)
- Receiving real-time payment events from Razorpay via webhooks
- Storing and retrieving payment status per user per order from PostgreSQL

**It does NOT handle:**
- User authentication or login
- Product catalog or cart
- Shipping or order fulfillment
- Frontend UI

Those belong in separate services. This service is responsible for one thing only — payments.

---

## Why Go?

| Feature | Go | Node.js | Java |
|---|---|---|---|
| Performance | Very fast — compiled binary | Moderate — interpreted | Fast but heavy JVM startup |
| Memory usage | ~10–20 MB per instance | ~100–200 MB | ~200–500 MB |
| Concurrency | Built-in goroutines — handles thousands of concurrent requests easily | Event loop — single threaded | Thread-based — complex |
| Cold start | Near instant | Slow | Very slow |
| Deployment | Single binary — no runtime needed | Needs Node installed | Needs JVM installed |
| Type safety | Strongly typed — catches bugs at compile time | Weakly typed (unless TypeScript) | Strongly typed |

**For a payments service specifically**, Go is ideal because:
- Payment APIs must be fast and reliable — Go's performance is close to C/C++
- A single Go binary handles 10,000+ concurrent requests with minimal memory
- Strong typing means fewer bugs in financial calculations
- The standard library handles cryptography (HMAC-SHA256 for signature verification) without third-party dependencies

---

## Why PostgreSQL?

| Feature | PostgreSQL | MySQL | MongoDB | Redis |
|---|---|---|---|---|
| ACID transactions | Full support | Full support | Partial | No |
| UUID support | Native | Plugin needed | ObjectID only | No |
| JSON support | Native JSONB | Limited | Native | No |
| Reliability | Battle-tested 30+ years | Battle-tested | Newer | In-memory only |
| Cloud options | Neon, Supabase, RDS | RDS, PlanetScale | Atlas | Upstash |

**For payments specifically**, PostgreSQL is the right choice because:
- **ACID compliance** — when money is involved, you need guaranteed consistency. If a payment update fails halfway, Postgres rolls it back. MongoDB does not guarantee this by default.
- **UUID primary keys** — orders get globally unique IDs, safe to expose in APIs
- **`gen_random_uuid()`** — Postgres generates UUIDs natively, no application code needed
- **`UNIQUE` constraint on `razorpay_order_id`** — database-level guarantee that no duplicate orders exist, even under race conditions
- **`IF NOT EXISTS`** — safe schema initialization on every startup without manual migrations

---

## Why Razorpay?

- Built specifically for Indian payments — supports UPI, NetBanking, Cards, Wallets
- Test mode with test cards — no real money needed during development
- HMAC-SHA256 signature system — cryptographically verifiable payments, not just a flag
- Webhook support — server-to-server notification when payment completes
- Free to integrate — pay only per transaction in production (2% per transaction)

---

## What is a Webhook and Why Use It?

### The Problem Without Webhooks

```
User pays on Razorpay → browser closes / crashes / loses internet
                      → your backend never gets called
                      → order stays "created" forever in DB
                      → user paid but your system thinks they didn't
```

### How Webhooks Solve This

```
User pays on Razorpay
        ↓
Razorpay's servers directly call YOUR server
        ↓
POST https://yourapp.com/api/v1/webhook
        ↓
Your server updates order to "paid"
        ↓
Works even if the user's browser crashed
```

A webhook is Razorpay calling your backend directly — it does not go through the user's browser at all. This is why payment systems always use webhooks as a safety net.

### Verify vs Webhook — What's the Difference?

| | `/payments/verify` | Webhook |
|---|---|---|
| Who calls it | Your frontend (browser) | Razorpay's servers directly |
| When | Immediately after payment in the same browser session | Asynchronously, can be seconds or minutes later |
| Reliability | Can fail if browser crashes | Always delivered — Razorpay retries if your server is down |
| Use case | Immediate UI feedback | Source of truth for payment status |

**In production you need both.** Verify for immediate user feedback, webhook as the guaranteed backup.

### How to Get Your Webhook Secret

1. Go to [dashboard.razorpay.com](https://dashboard.razorpay.com)
2. Settings → Webhooks → Add New Webhook
3. Enter your public URL: `https://yourapp.com/api/v1/webhook`
4. Select events: `payment.captured`, `payment.failed`
5. Razorpay generates a **Webhook Secret** — copy it to `WEBHOOK_SECRET` in your `.env`

> **Local development**: Webhook requires a public URL. Use [ngrok](https://ngrok.com) (`ngrok http 8080`) to expose your local server temporarily. The webhook route is currently commented out in `main.go` for local development — uncomment when deploying.

---

## Project Structure

```
payments-service/
├── main.go                  # Server entry point — routing, middleware, graceful shutdown
├── config/
│   └── config.go            # Loads and validates all environment variables
├── handlers/
│   ├── order.go             # POST /api/v1/orders
│   ├── payment.go           # POST /api/v1/payments/verify  GET /api/v1/payments/:order_id
│   └── webhook.go           # POST /api/v1/webhook
├── services/
│   ├── razorpay.go          # Razorpay API calls + HMAC signature verification
│   └── payment.go           # All business logic — create, verify, status, webhook processing
├── db/
│   └── postgres.go          # Connection pool, schema initialization, health check
├── models/
│   └── order.go             # All request/response structs and DB model
├── middleware/
│   └── auth.go              # API key auth, request logger, CORS, panic recovery
├── go.mod                   # Go module dependencies
├── .env.example             # Environment variable template
├── demo.html                # Browser-based demo for testing the full payment flow
├── test_api.http            # VS Code REST Client test file
└── README.md                # This file
```

---

## Payment Flow — End to End

```
┌─────────────┐         ┌──────────────────┐         ┌─────────────┐
│   Frontend  │         │ payments-service │         │  Razorpay   │
│  (Browser)  │         │   (This repo)    │         │    API      │
└──────┬──────┘         └────────┬─────────┘         └──────┬──────┘
       │                         │                           │
       │  1. POST /api/v1/orders │                           │
       │  { user_id, amount }    │                           │
       │ ───────────────────────►│                           │
       │                         │  2. Create order          │
       │                         │ ─────────────────────────►│
       │                         │                           │
       │                         │  3. { razorpay_order_id } │
       │                         │ ◄─────────────────────────│
       │                         │                           │
       │                         │  4. Save to PostgreSQL    │
       │                         │  status = "created"       │
       │                         │                           │
       │  5. Return order data   │                           │
       │  { razorpay_order_id,   │                           │
       │    key_id, amount }     │                           │
       │ ◄───────────────────────│                           │
       │                         │                           │
       │  6. Open Razorpay       │                           │
       │     Checkout SDK        │                           │
       │ ──────────────────────────────────────────────────►│
       │                         │                           │
       │  7. User pays           │                           │
       │ ◄──────────────────────────────────────────────────│
       │  { payment_id,          │                           │
       │    signature }          │                           │
       │                         │                           │
       │  8. POST /payments/verify                           │
       │  { order_id,            │                           │
       │    payment_id,          │                           │
       │    signature }          │                           │
       │ ───────────────────────►│                           │
       │                         │  9. HMAC verify           │
       │                         │  signature check          │
       │                         │                           │
       │                         │  10. UPDATE orders        │
       │                         │  SET status = "paid"      │
       │                         │                           │
       │  11. { status: "paid" } │                           │
       │ ◄───────────────────────│                           │
       │                         │                           │
       │                         │◄──────────────────────────│
       │                         │  12. Webhook (backup)     │
       │                         │  payment.captured event   │
       │                         │  (production only)        │
```

---

## Getting Started

### Prerequisites

- Go 1.21+ — [download](https://go.dev/dl/)
- PostgreSQL database — local or [Neon.tech](https://neon.tech) (free cloud)
- Razorpay account — [dashboard.razorpay.com](https://dashboard.razorpay.com) (free test keys)

### 1. Clone and install dependencies

```bash
cd payments-service
go mod tidy
```

### 2. Set up environment variables

```bash
cp .env.example .env
# Edit .env with your values — see section below for where to get each value
```

### 3. Run the server

```bash
go run main.go
```

Expected output:
```
connected to postgres
database schema initialized
server listening on :8080
```

### 4. Verify it's working

```bash
curl http://localhost:8080/health
```

Response:
```json
{
  "status": "healthy",
  "service": "payments-microservice",
  "database": "connected",
  "timestamp": "2026-04-30T10:00:00Z"
}
```

---

## Environment Variables — Where to Get Each One

### `RAZORPAY_KEY_ID` and `RAZORPAY_KEY_SECRET`

1. Sign up at [dashboard.razorpay.com](https://dashboard.razorpay.com)
2. Go to **Settings → API Keys**
3. Make sure you are in **Test Mode** (toggle at top left)
4. Click **Generate Test Key**
5. You get `rzp_test_XXXXXXXXXX` (Key ID) and a secret key
6. Copy both to your `.env`

> For production: generate **Live Keys** from the same page after KYC verification

### `WEBHOOK_SECRET`

> **For local development** — you can set this to any string like `my_secret_123`. Since the webhook route is commented out locally, this value is not actively used yet.

For production:
1. Go to **Settings → Webhooks → Add New Webhook**
2. Enter your public URL: `https://yourapp.com/api/v1/webhook`
3. Select `payment.captured` and `payment.failed`
4. Razorpay shows a generated **Webhook Secret** — copy it here

### `DATABASE_URL`

**Option A — Neon.tech (free cloud PostgreSQL, recommended for quick setup)**
1. Go to [neon.tech](https://neon.tech) → Sign up free
2. Create a new project → database name: `payments_db`
3. Go to **Dashboard → Connection Details**
4. Copy the connection string — looks like:
   ```
   postgresql://user:password@ep-xxx.us-east-1.aws.neon.tech/neondb?sslmode=require
   ```

**Option B — Local PostgreSQL**
```bash
brew install postgresql@16
brew services start postgresql@16
createdb payments_db
# Connection string:
DATABASE_URL=postgres://postgres:password@localhost:5432/payments_db
```

### `PORT`

The port your server listens on. Default is `8080`. Change if that port is already in use.

### `API_KEY`

This is a secret you create yourself — it protects your API endpoints from unauthorized access. Any string works, but use something strong in production.

Generate a strong one:
```bash
openssl rand -hex 32
# Example output: a3f9c2e1b4d8f7a6c5e2d1b0a9f8e7d6c5b4a3f2e1d0c9b8a7f6e5d4c3b2a1f0
```

Use this value in your `.env` and in the `X-API-Key` header when calling the API.

---

## API Reference with cURL

### Health Check

No authentication required.

```bash
curl http://localhost:8080/health
```

Response:
```json
{
  "status": "healthy",
  "service": "payments-microservice",
  "database": "connected",
  "timestamp": "2026-04-30T10:00:00Z"
}
```

---

### Create Order

```bash
curl -X POST http://localhost:8080/api/v1/orders \
  -H "Content-Type: application/json" \
  -H "X-API-Key: test_api_key_123" \
  -d '{
    "user_id": "user_001",
    "amount": 50000,
    "currency": "INR",
    "idempotency_key": "order-user001-cart42"
  }'
```

Response `201 Created`:
```json
{
  "message": "order created",
  "data": {
    "order_id": "550e8400-e29b-41d4-a716-446655440000",
    "user_id": "user_001",
    "razorpay_order_id": "order_QxXXXXXXXXXXXX",
    "amount": 50000,
    "currency": "INR",
    "status": "created",
    "key_id": "rzp_test_XXXXXXXXXX"
  }
}
```

> `amount` is always in **paise** — 50000 paise = ₹500
> `key_id` is returned so the frontend can initialize Razorpay SDK without a separate config call
> `idempotency_key` is optional — if provided, sending the same request again returns the same order instead of creating a duplicate

---

### Verify Payment

Called after Razorpay checkout completes on the frontend. Razorpay gives the frontend three values — send all three here.

```bash
curl -X POST http://localhost:8080/api/v1/payments/verify \
  -H "Content-Type: application/json" \
  -H "X-API-Key: test_api_key_123" \
  -d '{
    "razorpay_order_id": "order_QxXXXXXXXXXXXX",
    "razorpay_payment_id": "pay_XXXXXXXXXXXXXXXXX",
    "razorpay_signature": "hmac_sha256_signature_from_razorpay"
  }'
```

Response `200 OK` (payment verified):
```json
{
  "message": "payment verified successfully",
  "order_id": "550e8400-e29b-41d4-a716-446655440000",
  "user_id": "user_001",
  "razorpay_order_id": "order_QxXXXXXXXXXXXX",
  "razorpay_payment_id": "pay_XXXXXXXXXXXXXXXXX",
  "amount": 50000,
  "currency": "INR",
  "status": "paid",
  "updated_at": "2026-04-30T10:05:00Z"
}
```

Response `400` (invalid signature):
```json
{
  "error": "invalid payment signature",
  "code": "VERIFICATION_FAILED"
}
```

---

### Get Payment Status

```bash
curl http://localhost:8080/api/v1/payments/order_QxXXXXXXXXXXXX \
  -H "X-API-Key: test_api_key_123"
```

Response `200 OK`:
```json
{
  "message": "payment status fetched",
  "data": {
    "order_id": "550e8400-e29b-41d4-a716-446655440000",
    "user_id": "user_001",
    "razorpay_order_id": "order_QxXXXXXXXXXXXX",
    "razorpay_payment_id": "pay_XXXXXXXXXXXXXXXXX",
    "amount": 50000,
    "currency": "INR",
    "status": "paid",
    "created_at": "2026-04-30T10:00:00Z",
    "updated_at": "2026-04-30T10:05:00Z"
  }
}
```

---

### Webhook (Production Only)

This endpoint is called directly by Razorpay's servers — not by your frontend. No `X-API-Key` needed. Razorpay sends its own `X-Razorpay-Signature` header instead.

> This route is **commented out in `main.go`** for local development. Uncomment when deploying to a server with a public URL.

```bash
# Simulate a payment.captured event (for testing)
curl -X POST http://localhost:8080/api/v1/webhook \
  -H "Content-Type: application/json" \
  -H "X-Razorpay-Signature: your_computed_hmac_here" \
  -d '{
    "event": "payment.captured",
    "payload": {
      "payment": {
        "entity": {
          "id": "pay_XXXXXXXXXXXXXXXXX",
          "order_id": "order_QxXXXXXXXXXXXX",
          "status": "captured",
          "amount": 50000,
          "currency": "INR"
        }
      }
    }
  }'
```

Response `200 OK`:
```json
{ "status": "ok" }
```

---

### Error Responses

All errors follow this format:

```json
{
  "error": "human readable message",
  "code": "MACHINE_READABLE_CODE"
}
```

| HTTP Status | Code | Meaning |
|---|---|---|
| 400 | `INVALID_REQUEST` | Missing or invalid request body fields |
| 401 | `MISSING_API_KEY` | `X-API-Key` header not provided |
| 401 | `INVALID_API_KEY` | Wrong API key |
| 400 | `VERIFICATION_FAILED` | Razorpay signature does not match |
| 404 | `ORDER_NOT_FOUND` | No order found for given `order_id` |
| 500 | `ORDER_CREATE_FAILED` | Razorpay API or database error |
| 503 | — | Health check — database unreachable |

---

## Database Schema

Tables are created automatically on server startup. No manual migration needed.

```sql
CREATE TABLE orders (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id             VARCHAR(100) NOT NULL DEFAULT 'anonymous',
    amount              BIGINT NOT NULL,               -- always in paise
    currency            VARCHAR(10) DEFAULT 'INR',
    razorpay_order_id   VARCHAR(100) UNIQUE,           -- from Razorpay
    razorpay_payment_id VARCHAR(100),                  -- set after payment
    status              VARCHAR(20) DEFAULT 'created', -- created | paid | failed | refunded
    created_at          TIMESTAMP DEFAULT NOW(),
    updated_at          TIMESTAMP DEFAULT NOW()
);

CREATE TABLE idempotency_keys (
    key        VARCHAR(255) PRIMARY KEY,  -- client-provided unique key
    order_id   UUID NOT NULL,             -- maps to orders.id
    created_at TIMESTAMP DEFAULT NOW()
);
```

**Order status lifecycle:**
```
created → paid      (payment verified successfully)
created → failed    (payment failed or cancelled)
paid    → refunded  (future: refund processed)
```

---

## Testing the Demo UI

Open `demo.html` in your browser:

```bash
open demo.html
```

**Test card details:**
```
Card Number : 5267 3181 8797 5449
Expiry      : 02/35
CVV         : 123
Name        : any value
OTP         : 1234  (always works in test mode — no real SMS sent)
```

---

## Moving to Production

### Step 1 — Switch to Live Razorpay Keys

1. Complete KYC on Razorpay dashboard
2. Settings → API Keys → **Generate Live Key**
3. Replace `rzp_test_*` with `rzp_live_*` in your environment variables
4. All real payments will now be processed

### Step 2 — Enable Webhook

In `main.go`, uncomment these two lines:

```go
// Line 1 — uncomment this:
webhookHandler := handlers.NewWebhookHandler(paymentService, razorpayService, cfg.WebhookSecret)
// Also remove the line: _ = razorpayService

// Line 2 — uncomment this:
router.POST("/api/v1/webhook", webhookHandler.HandleWebhook)
```

Then configure the webhook in Razorpay dashboard with your production URL.

### Step 3 — Deploy the Server

**Option A — Railway (simplest, free tier available)**
```bash
# Install Railway CLI
npm install -g @railway/cli
railway login
railway init
railway up
```

**Option B — Docker**
```dockerfile
FROM golang:1.21-alpine AS builder
WORKDIR /app
COPY . .
RUN go build -o payments-service .

FROM alpine:latest
WORKDIR /app
COPY --from=builder /app/payments-service .
EXPOSE 8080
CMD ["./payments-service"]
```

```bash
docker build -t payments-service .
docker run -p 8080:8080 --env-file .env payments-service
```

**Option C — AWS EC2 / DigitalOcean**
```bash
go build -o payments-service .
scp payments-service user@your-server:/app/
# Set environment variables on the server
# Run with systemd or pm2
```

### Step 4 — Production Database

Replace Neon free tier with a production PostgreSQL:
- **AWS RDS PostgreSQL** — most reliable, paid
- **Neon Pro** — serverless, scales to zero, good for startups
- **Supabase** — free tier with 500MB, good for small apps

### Step 5 — Harden Security

**Replace wildcard CORS** in `middleware/auth.go`:
```go
// Change this:
c.Header("Access-Control-Allow-Origin", "*")

// To your actual frontend domain:
c.Header("Access-Control-Allow-Origin", "https://yourapp.com")
```

**Use a secrets manager** instead of `.env` file:
- AWS Secrets Manager
- HashiCorp Vault
- Railway / Render environment variable UI (never commit `.env` to git)

**Add rate limiting** to prevent API abuse:
```bash
go get golang.org/x/time/rate
```

**Add structured logging** (replace `log.Printf` with `zerolog` or `zap`):
```bash
go get go.uber.org/zap
```

### Step 6 — Add HTTPS

Your production server must use HTTPS — Razorpay will not send webhooks to plain HTTP URLs.

- Use **Caddy** as a reverse proxy (auto HTTPS with Let's Encrypt)
- Or use your cloud provider's load balancer with SSL termination

### Production Checklist

- [ ] Live Razorpay keys configured
- [ ] Webhook route uncommented and `WEBHOOK_SECRET` set
- [ ] CORS restricted to your domain
- [ ] Strong `API_KEY` generated (`openssl rand -hex 32`)
- [ ] Production PostgreSQL database (not Neon free tier)
- [ ] HTTPS configured
- [ ] `.env` file not committed to git (check `.gitignore`)
- [ ] Logs going to a log aggregator (Datadog, CloudWatch, Papertrail)
- [ ] Health check endpoint monitored by uptime service (UptimeRobot — free)

---

## Calling This Service from Another Microservice

Any service in your stack can call this API using plain HTTP. No special SDK needed.

**Node.js / Express (Axios):**
```javascript
const axios = require('axios');

// Step 1: Create order
const { data } = await axios.post(
  'http://payments-service:8080/api/v1/orders',
  { user_id: 'user_123', amount: 50000, currency: 'INR' },
  { headers: { 'X-API-Key': process.env.PAYMENTS_API_KEY } }
);
const { razorpay_order_id, key_id } = data.data;

// Step 2: Open Razorpay on frontend using razorpay_order_id + key_id

// Step 3: After payment, verify
const verify = await axios.post(
  'http://payments-service:8080/api/v1/payments/verify',
  {
    razorpay_order_id,
    razorpay_payment_id,  // from Razorpay checkout callback
    razorpay_signature,   // from Razorpay checkout callback
  },
  { headers: { 'X-API-Key': process.env.PAYMENTS_API_KEY } }
);
```

**Python (requests):**
```python
import requests

headers = {'X-API-Key': 'your_api_key', 'Content-Type': 'application/json'}

# Create order
res = requests.post('http://payments-service:8080/api/v1/orders',
    json={'user_id': 'user_123', 'amount': 50000, 'currency': 'INR'},
    headers=headers)
order = res.json()['data']

# Check status
status = requests.get(
    f"http://payments-service:8080/api/v1/payments/{order['razorpay_order_id']}",
    headers=headers)
```
