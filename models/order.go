package models

import "time"

type OrderStatus string

const (
	StatusCreated  OrderStatus = "created"
	StatusPaid     OrderStatus = "paid"
	StatusFailed   OrderStatus = "failed"
	StatusRefunded OrderStatus = "refunded"
)

type Order struct {
	ID                string      `json:"id"                            db:"id"`
	UserID            string      `json:"user_id"                       db:"user_id"`
	Amount            int64       `json:"amount"                        db:"amount"`
	Currency          string      `json:"currency"                      db:"currency"`
	RazorpayOrderID   string      `json:"razorpay_order_id"             db:"razorpay_order_id"`
	RazorpayPaymentID string      `json:"razorpay_payment_id,omitempty" db:"razorpay_payment_id"`
	Status            OrderStatus `json:"status"                        db:"status"`
	CreatedAt         time.Time   `json:"created_at"                    db:"created_at"`
	UpdatedAt         time.Time   `json:"updated_at"                    db:"updated_at"`
}

type CreateOrderRequest struct {
	UserID         string `json:"user_id"         binding:"required"`
	Amount         int64  `json:"amount"          binding:"required,min=100"`
	Currency       string `json:"currency"`
	IdempotencyKey string `json:"idempotency_key"`
}

type CreateOrderResponse struct {
	OrderID         string      `json:"order_id"`
	UserID          string      `json:"user_id"`
	RazorpayOrderID string      `json:"razorpay_order_id"`
	Amount          int64       `json:"amount"`
	Currency        string      `json:"currency"`
	Status          OrderStatus `json:"status"`
	KeyID           string      `json:"key_id"`
}

type VerifyPaymentRequest struct {
	RazorpayOrderID   string `json:"razorpay_order_id"   binding:"required"`
	RazorpayPaymentID string `json:"razorpay_payment_id" binding:"required"`
	RazorpaySignature string `json:"razorpay_signature"  binding:"required"`
}

type VerifyPaymentResponse struct {
	Message           string      `json:"message"`
	OrderID           string      `json:"order_id"`
	UserID            string      `json:"user_id"`
	RazorpayOrderID   string      `json:"razorpay_order_id"`
	RazorpayPaymentID string      `json:"razorpay_payment_id"`
	Amount            int64       `json:"amount"`
	Currency          string      `json:"currency"`
	Status            OrderStatus `json:"status"`
	UpdatedAt         time.Time   `json:"updated_at"`
}

type PaymentStatusResponse struct {
	OrderID           string      `json:"order_id"`
	UserID            string      `json:"user_id"`
	RazorpayOrderID   string      `json:"razorpay_order_id"`
	RazorpayPaymentID string      `json:"razorpay_payment_id,omitempty"`
	Amount            int64       `json:"amount"`
	Currency          string      `json:"currency"`
	Status            OrderStatus `json:"status"`
	CreatedAt         time.Time   `json:"created_at"`
	UpdatedAt         time.Time   `json:"updated_at"`
}

type WebhookPayload struct {
	Entity    string             `json:"entity"`
	AccountID string             `json:"account_id"`
	Event     string             `json:"event"`
	Contains  []string           `json:"contains"`
	Payload   WebhookPayloadData `json:"payload"`
}

type WebhookPayloadData struct {
	Payment *WebhookPaymentData `json:"payment,omitempty"`
}

type WebhookPaymentData struct {
	Entity WebhookPaymentEntity `json:"entity"`
}

type WebhookPaymentEntity struct {
	ID       string `json:"id"`
	OrderID  string `json:"order_id"`
	Status   string `json:"status"`
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
}

type ErrorResponse struct {
	Error string `json:"error"`
	Code  string `json:"code,omitempty"`
}

type SuccessResponse struct {
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}
