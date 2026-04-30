# Payments Microservice - End-to-End Hinglish Guide

Yeh document `payments-service` ko zero se samjhata hai: microservice kya hoti hai, yeh service kis kaam aati hai, Go mein kyun likhi gayi hai, har file kya karti hai, payment flow kaise chalta hai, database mein kya save hota hai, aur isko run/test kaise karna hai.

---

## 1. Microservice Kya Hoti Hai?

Microservice ka simple matlab hai: ek chhoti independent service jo ek specific kaam karti hai.

Example:

- `user-service`: login/signup/user profile handle karegi
- `order-service`: cart/order creation handle karegi
- `payments-service`: payment create/verify/status handle karegi
- `notification-service`: SMS/email/WhatsApp bhejegi

Is project mein `payments-service` sirf payments ke kaam ke liye banayi gayi hai. Iska kaam Razorpay se baat karna, payment order banana, payment verify karna, aur payment ka status database mein maintain karna hai.

---

## 2. Yeh Service Meri Application Mein Kis Kaam Aayegi?

Agar tumhari app ecommerce, subscription, booking, recharge, wallet, course-selling, SaaS billing, ya paid feature unlock karti hai, to payment flow chahiye hota hai.

Frontend directly Razorpay secret key use nahi kar sakta, kyunki secret browser mein expose ho jayega. Isliye backend microservice chahiye:

1. Frontend bolta hai: "500 rupaye ka order create karo."
2. Payments service Razorpay mein order create karti hai.
3. Razorpay ek `razorpay_order_id` deta hai.
4. Frontend Razorpay Checkout open karta hai.
5. User payment karta hai.
6. Razorpay frontend ko payment id aur signature deta hai.
7. Frontend payments service ko verify karne bhejta hai.
8. Service signature verify karke DB mein order ko `paid` mark karti hai.
9. Razorpay webhook bhi bhejta hai, jisse backend ko final confirmation mil sakti hai.

Iska fayda: payment logic centralized, secure, reusable aur independent ho jata hai.

---

## 3. Tech Stack

Is project mein yeh technologies use ho rahi hain:

- Go/Golang: backend service language
- Gin: HTTP API framework
- PostgreSQL: payment/order data store karne ke liye database
- pgx: Go se PostgreSQL connect karne ka driver
- Razorpay Go SDK: Razorpay API call karne ke liye
- godotenv: `.env` file se config load karne ke liye

`go.mod` ke hisaab se module name `payments-service` hai aur Go version `1.23` set hai.

---

## 4. Go/Golang Mein Kyun Likhi Gayi?

Payments service ke liye Go practical choice hai:

- Fast startup aur low memory usage
- High concurrency: bahut saare HTTP requests efficiently handle kar sakta hai
- Strong typing: request/response models clear rehte hain
- Simple deployment: compiled binary ban sakti hai
- Backend/microservice ecosystem strong hai
- `context` support: request timeout/cancellation handle karna easy

Payments mein reliability important hoti hai. Go simple, predictable aur production services ke liye kaafi common hai.

---

## 5. Project Structure

```text
payments-service/
├── main.go
├── config/
│   └── config.go
├── db/
│   └── postgres.go
├── handlers/
│   ├── order.go
│   ├── payment.go
│   └── webhook.go
├── middleware/
│   └── auth.go
├── models/
│   └── order.go
├── services/
│   ├── payment.go
│   └── razorpay.go
├── README.md
├── test_api.http
├── go.mod
└── go.sum
```

High-level split:

- `main.go`: app start, routes setup, dependencies connect
- `config`: environment variables load/validate
- `db`: PostgreSQL connection and tables
- `models`: data structures
- `handlers`: HTTP request/response layer
- `services`: business logic and Razorpay integration
- `middleware`: auth, logging, CORS, panic recovery
- `test_api.http`: manual API testing examples

---

## 6. Request Flow: Layer by Layer

Ek request generally aise travel karti hai:

```text
Client/Frontend
    ↓ HTTP request
Gin Router in main.go
    ↓ middleware
Handler
    ↓
PaymentService
    ↓
RazorpayService + PostgreSQL
    ↓
JSON response
```

Handler ka kaam HTTP samajhna hai. Service ka kaam actual business decision lena hai. DB layer ka kaam database connection/tables handle karna hai.

---

## 7. `main.go` - Service Ka Entry Point

`main.go` woh file hai jahan se program start hota hai.

Yeh steps karta hai:

1. `config.Load()` se environment variables load karta hai.
2. `db.New(cfg.DatabaseURL)` se PostgreSQL connect karta hai.
3. `database.InitSchema(...)` se required tables create karta hai agar already exist nahi karti.
4. Razorpay service banata hai.
5. Payment service banata hai.
6. HTTP handlers banata hai.
7. Gin router setup karta hai.
8. Middleware attach karta hai:
   - recovery
   - request logger
   - CORS
9. Routes define karta hai:
   - `GET /health`
   - `POST /api/v1/webhook`
   - `POST /api/v1/orders`
   - `POST /api/v1/payments/verify`
   - `GET /api/v1/payments/:order_id`
10. HTTP server start karta hai.
11. Shutdown signal aane par graceful shutdown karta hai.

Important point: webhook route API key middleware ke bahar hai, kyunki webhook Razorpay se aata hai. Uski security Razorpay signature se hoti hai.

---

## 8. `config/config.go` - Environment Config

Yeh file `.env` ya system environment se settings load karti hai.

Config fields:

- `RAZORPAY_KEY_ID`: Razorpay public key id
- `RAZORPAY_KEY_SECRET`: Razorpay secret key
- `WEBHOOK_SECRET`: Razorpay webhook signature verify karne ke liye
- `DATABASE_URL`: PostgreSQL connection string
- `PORT`: server port, default `8080`
- `API_KEY`: internal API authentication key

Validation behavior:

- `RAZORPAY_KEY_ID` missing ho to service start nahi hogi.
- `RAZORPAY_KEY_SECRET` missing ho to service start nahi hogi.
- `WEBHOOK_SECRET` missing ho to warning aayegi aur webhook signature verification disabled ho jayegi.
- `API_KEY` missing ho to warning aayegi aur API authentication disabled ho jayegi.

Production mein `WEBHOOK_SECRET` aur `API_KEY` empty nahi hone chahiye.

---

## 9. `db/postgres.go` - Database Connection Aur Schema

Yeh file PostgreSQL se connection banati hai.

Main functions:

- `New(databaseURL string)`: connection pool create karta hai aur DB ping karta hai.
- `InitSchema(ctx)`: tables create karta hai.
- `HealthCheck(ctx)`: database connected hai ya nahi check karta hai.
- `Close()`: connection pool close karta hai.

Tables:

### `orders`

```sql
CREATE TABLE IF NOT EXISTS orders (
  id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  amount              BIGINT NOT NULL,
  currency            VARCHAR(10) DEFAULT 'INR',
  razorpay_order_id   VARCHAR(100) UNIQUE,
  razorpay_payment_id VARCHAR(100),
  status              VARCHAR(20) DEFAULT 'created',
  created_at          TIMESTAMP DEFAULT NOW(),
  updated_at          TIMESTAMP DEFAULT NOW()
);
```

Yeh table har payment order store karti hai.

Status values:

- `created`: order create hua, payment pending hai
- `paid`: payment successful and verified
- `failed`: payment fail ho gayi
- `refunded`: refund state ke liye model mein value available hai, but current code refund flow implement nahi karta

### `idempotency_keys`

```sql
CREATE TABLE IF NOT EXISTS idempotency_keys (
  key        VARCHAR(255) PRIMARY KEY,
  order_id   UUID NOT NULL,
  created_at TIMESTAMP DEFAULT NOW()
);
```

Idempotency ka matlab: agar client same request repeat kar de, to duplicate Razorpay order create na ho. Same key se same order return ho sakta hai.

---

## 10. `models/order.go` - Data Structures

Yeh file request, response, DB model aur webhook payload ke structs define karti hai.

Important structs:

- `Order`: DB order record ka Go representation
- `CreateOrderRequest`: frontend se create order request
- `CreateOrderResponse`: order create hone ke baad response
- `VerifyPaymentRequest`: payment verification request
- `PaymentStatusResponse`: status endpoint ka response
- `WebhookPayload`: Razorpay webhook body
- `ErrorResponse`: error JSON shape
- `SuccessResponse`: success JSON shape

Example:

```go
type CreateOrderRequest struct {
    Amount         int64  `json:"amount" binding:"required,min=100"`
    Currency       string `json:"currency"`
    IdempotencyKey string `json:"idempotency_key"`
}
```

Yahan `amount` required hai aur minimum `100` hai. Razorpay amount usually paise mein hota hai, isliye `100` ka matlab Rs. 1.00.

---

## 11. `services/razorpay.go` - Razorpay Integration

Yeh service external Razorpay API ke saath kaam karti hai.

Main methods:

- `CreateOrder(amount, currency, receipt)`: Razorpay mein order create karta hai.
- `VerifyPaymentSignature(orderID, paymentID, signature)`: payment signature validate karta hai.
- `VerifyWebhookSignature(body, signature, webhookSecret)`: webhook signature validate karta hai.
- `FetchPayment(paymentID)`: Razorpay se payment fetch karne ka helper hai, current main flow mein use nahi ho raha.
- `GetKeyID()`: frontend ko Razorpay checkout open karne ke liye key id deta hai.

Signature verification ka idea:

```text
expected_signature = HMAC_SHA256(order_id + "|" + payment_id, key_secret)
```

Agar expected signature aur Razorpay se aayi signature match karte hain, payment genuine maana jata hai.

---

## 12. `services/payment.go` - Business Logic

Yeh project ki core file hai. Handler sirf request receive karta hai; actual kaam yahan hota hai.

### `CreateOrder`

Flow:

1. Request timeout 5 seconds set hota hai.
2. Agar `idempotency_key` diya hai, to pehle existing order check hota hai.
3. Currency empty hai to `INR` use hoti hai.
4. Receipt generate hoti hai.
5. Razorpay order create hota hai.
6. Razorpay order id DB mein save hoti hai.
7. Idempotency key background goroutine mein save hoti hai.
8. Response mein app order id, Razorpay order id, amount, currency, status aur key id return hota hai.

### `VerifyPayment`

Flow:

1. Frontend payment complete hone ke baad Razorpay se:
   - `razorpay_order_id`
   - `razorpay_payment_id`
   - `razorpay_signature`
   receive karta hai.
2. Frontend yeh backend ko bhejta hai.
3. Backend signature verify karta hai.
4. Signature valid ho to order DB mein `paid` mark hota hai.
5. Invalid signature ho to error return hota hai.

### `GetPaymentStatus`

Razorpay order id ke basis par DB se order fetch karta hai aur current status return karta hai.

### `ProcessWebhookPayment`

Razorpay webhook events process karta hai:

- `payment.captured`: order ko `paid` mark karta hai
- `payment.failed`: order ko `failed` mark karta hai
- other events: ignore/log

---

## 13. `handlers/order.go` - Create Order API

Endpoint:

```text
POST /api/v1/orders
```

Handler ka kaam:

1. JSON body bind/validate karta hai.
2. `paymentService.CreateOrder(...)` call karta hai.
3. Success par `201 Created` return karta hai.
4. Error par JSON error return karta hai.

Example request:

```json
{
  "amount": 50000,
  "currency": "INR",
  "idempotency_key": "unique-key-001"
}
```

`50000` ka matlab Rs. 500.00 hai.

---

## 14. `handlers/payment.go` - Verify Payment Aur Status API

Endpoints:

```text
POST /api/v1/payments/verify
GET  /api/v1/payments/:order_id
```

### Verify payment

Frontend Razorpay checkout ke baad yeh data bhejta hai:

```json
{
  "razorpay_order_id": "order_XXXXXXXXXXXXXXX",
  "razorpay_payment_id": "pay_XXXXXXXXXXXXXXXX",
  "razorpay_signature": "signature_from_razorpay"
}
```

Backend signature verify karta hai aur valid payment ko `paid` mark karta hai.

### Get payment status

`order_id` yahan Razorpay order id hai, internal UUID nahi.

Example:

```text
GET /api/v1/payments/order_XXXXXXXXXXXXXXX
```

---

## 15. `handlers/webhook.go` - Razorpay Webhook

Endpoint:

```text
POST /api/v1/webhook
```

Webhook ka matlab: Razorpay backend tumhare backend ko event push karta hai.

Why needed?

- Frontend verify call miss ho sakti hai.
- User payment ke baad browser close kar sakta hai.
- Network fail ho sakta hai.
- Webhook backend-to-backend confirmation deta hai.

Flow:

1. Raw request body read hoti hai.
2. Agar `WEBHOOK_SECRET` set hai, `X-Razorpay-Signature` verify hoti hai.
3. JSON payload parse hota hai.
4. Event type check hota hai.
5. `payment.captured` par order `paid`.
6. `payment.failed` par order `failed`.

Current code processing error par bhi HTTP 200 return karta hai taaki Razorpay retry na kare. Yeh deliberate behavior hai, lekin production mein is decision ko carefully evaluate karna chahiye.

---

## 16. `middleware/auth.go` - Common HTTP Middleware

Is file mein 4 middleware hain:

### `APIKeyAuth`

Protected APIs ke liye `X-API-Key` header check karta hai.

```text
X-API-Key: your_internal_api_key
```

Agar `API_KEY` config empty hai, auth skip hoti hai. Development mein okay, production mein risky.

### `RequestLogger`

Har request ka method, path, client IP, status code aur duration log karta hai.

### `CORS`

Browser frontend ko API call karne allow karta hai.

Current config:

```text
Access-Control-Allow-Origin: *
```

Production mein specific frontend domain allow karna better hai.

### `Recovery`

Agar panic aata hai to service crash nahi hoti; JSON error return hota hai.

---

## 17. End-to-End Payment Flow

```text
1. User checkout page par Pay button click karta hai
2. Frontend -> payments-service:
   POST /api/v1/orders
3. payments-service -> Razorpay:
   create order
4. Razorpay -> payments-service:
   razorpay_order_id
5. payments-service -> DB:
   order save with status created
6. payments-service -> Frontend:
   order data + key_id
7. Frontend:
   Razorpay Checkout open karta hai
8. User:
   card/UPI/netbanking se payment karta hai
9. Razorpay -> Frontend:
   payment_id + signature
10. Frontend -> payments-service:
   POST /api/v1/payments/verify
11. payments-service:
   HMAC signature verify karta hai
12. payments-service -> DB:
   status paid update karta hai
13. Razorpay -> payments-service:
   webhook payment.captured as backup
```

---

## 18. API Summary

| Method | Endpoint | Auth | Kaam |
|---|---|---|---|
| GET | `/health` | No | Service aur DB health check |
| POST | `/api/v1/orders` | `X-API-Key` | Razorpay order create |
| POST | `/api/v1/payments/verify` | `X-API-Key` | Payment signature verify |
| GET | `/api/v1/payments/:order_id` | `X-API-Key` | Payment/order status fetch |
| POST | `/api/v1/webhook` | Razorpay signature | Razorpay events receive |

---

## 19. How To Run Locally

### Step 1: Payments service folder mein jao

```bash
cd payments-service
```

### Step 2: Environment variables set karo

Example `.env`:

```env
RAZORPAY_KEY_ID=rzp_test_xxxxxxxxxx
RAZORPAY_KEY_SECRET=your_razorpay_secret
WEBHOOK_SECRET=your_webhook_secret
DATABASE_URL=postgres://postgres:password@localhost:5432/payments_db
PORT=8080
API_KEY=your_internal_api_key
```

### Step 3: PostgreSQL database create karo

```sql
CREATE DATABASE payments_db;
```

### Step 4: Dependencies install/update

```bash
go mod tidy
```

### Step 5: Run

```bash
go run main.go
```

### Step 6: Health check

```bash
curl http://localhost:8080/health
```

---

## 20. Important Security Points

Production mein yeh cheezein zaroor dhyan rakhna:

- `RAZORPAY_KEY_SECRET` frontend/browser mein kabhi expose mat karo.
- `API_KEY` strong random value rakho.
- `WEBHOOK_SECRET` set karo; warna webhook verification disabled rahegi.
- CORS mein `*` ki jagah actual frontend domain allow karo.
- HTTPS use karo.
- Logs mein secret values print mat karo.
- Payment status update idempotent rakho, because webhook aur frontend verify dono same payment update kar sakte hain.

---

## 21. Current Design Ki Practical Notes

Yeh code learning/demo aur small production base ke liye achha starting point hai, lekin production hardening ke liye kuch improvements useful honge:

- Proper DB migrations add karo instead of app startup schema creation.
- `idempotency_key` save currently background goroutine mein hoti hai; immediate duplicate requests mein race possible hai.
- Webhook processing error par 200 return hota hai; monitoring/alerting strong honi chahiye.
- `orders.status` plain string hai; DB check constraint add kar sakte ho.
- Refund flow model mein status hai, but actual refund endpoint/service nahi hai.
- Webhook payload ke liye more events support kar sakte ho.
- Observability ke liye structured logs, metrics, tracing add kar sakte ho.

---

## 22. Simple Mental Model

Is service ko ek payment counter samjho:

- Customer frontend se bolta hai: "Mujhe payment karni hai."
- Payment counter Razorpay se bill/order banwata hai.
- Customer Razorpay pe payment karta hai.
- Payment counter proof/signature verify karta hai.
- Payment counter apni register/database mein status update karta hai.
- Razorpay webhook se extra confirmation bhejta hai.

Bas yeh service tumhari app ka secure payment backend hai.

---

## 23. File-by-File One-Line Summary

| File | Kaam |
|---|---|
| `main.go` | App boot, DB connect, routes setup, server start/shutdown |
| `config/config.go` | `.env`/environment se config load |
| `db/postgres.go` | PostgreSQL connection pool, schema init, health check |
| `models/order.go` | Request/response/webhook/order structs |
| `services/razorpay.go` | Razorpay order creation and signature verification |
| `services/payment.go` | Core payment business logic |
| `handlers/order.go` | Create order HTTP endpoint |
| `handlers/payment.go` | Verify payment and get status endpoints |
| `handlers/webhook.go` | Razorpay webhook endpoint |
| `middleware/auth.go` | API key auth, logging, CORS, recovery |
| `test_api.http` | Manual API testing requests |
| `README.md` | Setup and usage documentation |
| `go.mod` | Go module and dependency list |

---

## 24. Ek Complete Example

Create order request:

```http
POST /api/v1/orders
Content-Type: application/json
X-API-Key: your_internal_api_key

{
  "amount": 50000,
  "currency": "INR",
  "idempotency_key": "checkout-123"
}
```

Response:

```json
{
  "message": "order created",
  "data": {
    "order_id": "internal-db-uuid",
    "razorpay_order_id": "order_XXXXXXXXXXXXXXX",
    "amount": 50000,
    "currency": "INR",
    "status": "created",
    "key_id": "rzp_test_xxxxxxxxxx"
  }
}
```

Payment verify request:

```http
POST /api/v1/payments/verify
Content-Type: application/json
X-API-Key: your_internal_api_key

{
  "razorpay_order_id": "order_XXXXXXXXXXXXXXX",
  "razorpay_payment_id": "pay_XXXXXXXXXXXXXXXX",
  "razorpay_signature": "signature_from_razorpay"
}
```

Response:

```json
{
  "message": "payment verified"
}
```

Status request:

```http
GET /api/v1/payments/order_XXXXXXXXXXXXXXX
X-API-Key: your_internal_api_key
```

---

## 25. Final Summary

Yeh `payments-service` ek independent Go microservice hai jo Razorpay payments ko securely handle karti hai. Frontend is service se order create karwata hai, Razorpay checkout payment leta hai, backend signature verify karta hai, aur PostgreSQL mein payment status maintain hota hai. Webhook backup confirmation ke liye hai. Code ka structure clean layers mein split hai: config, db, models, handlers, services, middleware.

Agar tumhe isko apni app mein use karna hai, to frontend/order service ko sirf HTTP APIs call karni hongi. Razorpay secret aur payment verification ka sensitive kaam backend ke andar rahega.
