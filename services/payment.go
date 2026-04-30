package services

import (
	"context"
	"fmt"
	"log"
	"time"

	"payments-service/db"
	"payments-service/models"
)

type PaymentService struct {
	db       *db.DB
	razorpay *RazorpayService
}

func NewPaymentService(database *db.DB, razorpay *RazorpayService) *PaymentService {
	return &PaymentService{
		db:       database,
		razorpay: razorpay,
	}
}

func (s *PaymentService) CreateOrder(ctx context.Context, req *models.CreateOrderRequest) (*models.CreateOrderResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if req.IdempotencyKey != "" {
		existing, err := s.getOrderByIdempotencyKey(ctx, req.IdempotencyKey)
		if err == nil && existing != nil {
			log.Printf("idempotent hit: key=%s order=%s", req.IdempotencyKey, existing.ID)
			return &models.CreateOrderResponse{
				OrderID:         existing.ID,
				UserID:          existing.UserID,
				RazorpayOrderID: existing.RazorpayOrderID,
				Amount:          existing.Amount,
				Currency:        existing.Currency,
				Status:          existing.Status,
				KeyID:           s.razorpay.GetKeyID(),
			}, nil
		}
	}

	currency := req.Currency
	if currency == "" {
		currency = "INR"
	}

	receipt := fmt.Sprintf("rcpt_%d", time.Now().UnixNano())
	rzpOrder, err := s.razorpay.CreateOrder(req.Amount, currency, receipt)
	if err != nil {
		return nil, fmt.Errorf("razorpay create order: %w", err)
	}

	razorpayOrderID, ok := rzpOrder["id"].(string)
	if !ok {
		return nil, fmt.Errorf("invalid razorpay response: missing order id")
	}

	order, err := s.saveOrder(ctx, req.UserID, req.Amount, currency, razorpayOrderID)
	if err != nil {
		return nil, fmt.Errorf("save order: %w", err)
	}

	if req.IdempotencyKey != "" {
		go func() {
			bgCtx, bgCancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer bgCancel()
			if err := s.saveIdempotencyKey(bgCtx, req.IdempotencyKey, order.ID); err != nil {
				log.Printf("save idempotency key: %v", err)
			}
		}()
	}

	return &models.CreateOrderResponse{
		OrderID:         order.ID,
		UserID:          order.UserID,
		RazorpayOrderID: order.RazorpayOrderID,
		Amount:          order.Amount,
		Currency:        order.Currency,
		Status:          order.Status,
		KeyID:           s.razorpay.GetKeyID(),
	}, nil
}

func (s *PaymentService) VerifyPayment(ctx context.Context, req *models.VerifyPaymentRequest) (*models.VerifyPaymentResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if !s.razorpay.VerifyPaymentSignature(req.RazorpayOrderID, req.RazorpayPaymentID, req.RazorpaySignature) {
		return nil, fmt.Errorf("invalid payment signature")
	}

	if err := s.updateOrderAfterPayment(ctx, req.RazorpayOrderID, req.RazorpayPaymentID); err != nil {
		log.Printf("CRITICAL: payment %s verified but db update failed: %v", req.RazorpayPaymentID, err)
		return nil, fmt.Errorf("db update after payment: %w", err)
	}

	order, err := s.getOrderByRazorpayID(ctx, req.RazorpayOrderID)
	if err != nil {
		return nil, fmt.Errorf("fetch updated order: %w", err)
	}

	log.Printf("payment verified: order=%s user=%s payment=%s", req.RazorpayOrderID, order.UserID, req.RazorpayPaymentID)

	return &models.VerifyPaymentResponse{
		Message:           "payment verified successfully",
		OrderID:           order.ID,
		UserID:            order.UserID,
		RazorpayOrderID:   order.RazorpayOrderID,
		RazorpayPaymentID: order.RazorpayPaymentID,
		Amount:            order.Amount,
		Currency:          order.Currency,
		Status:            order.Status,
		UpdatedAt:         order.UpdatedAt,
	}, nil
}

func (s *PaymentService) GetPaymentStatus(ctx context.Context, orderID string) (*models.PaymentStatusResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	order, err := s.getOrderByRazorpayID(ctx, orderID)
	if err != nil {
		return nil, fmt.Errorf("order not found for id %s: %w", orderID, err)
	}

	return &models.PaymentStatusResponse{
		OrderID:           order.ID,
		UserID:            order.UserID,
		RazorpayOrderID:   order.RazorpayOrderID,
		RazorpayPaymentID: order.RazorpayPaymentID,
		Amount:            order.Amount,
		Currency:          order.Currency,
		Status:            order.Status,
		CreatedAt:         order.CreatedAt,
		UpdatedAt:         order.UpdatedAt,
	}, nil
}

func (s *PaymentService) ProcessWebhookPayment(ctx context.Context, event string, entity *models.WebhookPaymentEntity) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	switch event {
	case "payment.captured":
		log.Printf("webhook: payment.captured order=%s payment=%s", entity.OrderID, entity.ID)
		return s.updateOrderAfterPayment(ctx, entity.OrderID, entity.ID)
	case "payment.failed":
		log.Printf("webhook: payment.failed order=%s", entity.OrderID)
		return s.updateOrderStatus(ctx, entity.OrderID, models.StatusFailed)
	default:
		log.Printf("webhook: unhandled event=%s", event)
		return nil
	}
}

func (s *PaymentService) saveOrder(ctx context.Context, userID string, amount int64, currency, razorpayOrderID string) (*models.Order, error) {
	var order models.Order
	err := s.db.Pool.QueryRow(ctx, `
		INSERT INTO orders (user_id, amount, currency, razorpay_order_id, status)
		VALUES ($1, $2, $3, $4, 'created')
		RETURNING id, user_id, amount, currency, razorpay_order_id, status, created_at, updated_at
	`, userID, amount, currency, razorpayOrderID).Scan(
		&order.ID,
		&order.UserID,
		&order.Amount,
		&order.Currency,
		&order.RazorpayOrderID,
		&order.Status,
		&order.CreatedAt,
		&order.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("insert order: %w", err)
	}
	return &order, nil
}

func (s *PaymentService) updateOrderAfterPayment(ctx context.Context, razorpayOrderID, razorpayPaymentID string) error {
	result, err := s.db.Pool.Exec(ctx, `
		UPDATE orders
		SET status = 'paid', razorpay_payment_id = $1, updated_at = NOW()
		WHERE razorpay_order_id = $2
	`, razorpayPaymentID, razorpayOrderID)
	if err != nil {
		return fmt.Errorf("update order: %w", err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("order not found: razorpay_order_id=%s", razorpayOrderID)
	}
	return nil
}

func (s *PaymentService) updateOrderStatus(ctx context.Context, razorpayOrderID string, status models.OrderStatus) error {
	_, err := s.db.Pool.Exec(ctx, `
		UPDATE orders SET status = $1, updated_at = NOW()
		WHERE razorpay_order_id = $2
	`, string(status), razorpayOrderID)
	if err != nil {
		return fmt.Errorf("update order status: %w", err)
	}
	return nil
}

func (s *PaymentService) getOrderByRazorpayID(ctx context.Context, razorpayOrderID string) (*models.Order, error) {
	var order models.Order
	err := s.db.Pool.QueryRow(ctx, `
		SELECT id, user_id, amount, currency, razorpay_order_id,
		       COALESCE(razorpay_payment_id, '') AS razorpay_payment_id,
		       status, created_at, updated_at
		FROM orders
		WHERE razorpay_order_id = $1
	`, razorpayOrderID).Scan(
		&order.ID,
		&order.UserID,
		&order.Amount,
		&order.Currency,
		&order.RazorpayOrderID,
		&order.RazorpayPaymentID,
		&order.Status,
		&order.CreatedAt,
		&order.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("fetch order: %w", err)
	}
	return &order, nil
}

func (s *PaymentService) getOrderByIdempotencyKey(ctx context.Context, key string) (*models.Order, error) {
	var order models.Order
	err := s.db.Pool.QueryRow(ctx, `
		SELECT o.id, o.user_id, o.amount, o.currency, o.razorpay_order_id,
		       COALESCE(o.razorpay_payment_id, '') AS razorpay_payment_id,
		       o.status, o.created_at, o.updated_at
		FROM orders o
		JOIN idempotency_keys ik ON ik.order_id = o.id
		WHERE ik.key = $1
	`, key).Scan(
		&order.ID,
		&order.UserID,
		&order.Amount,
		&order.Currency,
		&order.RazorpayOrderID,
		&order.RazorpayPaymentID,
		&order.Status,
		&order.CreatedAt,
		&order.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &order, nil
}

func (s *PaymentService) saveIdempotencyKey(ctx context.Context, key, orderID string) error {
	_, err := s.db.Pool.Exec(ctx, `
		INSERT INTO idempotency_keys (key, order_id)
		VALUES ($1, $2)
		ON CONFLICT (key) DO NOTHING
	`, key, orderID)
	if err != nil {
		return fmt.Errorf("save idempotency key: %w", err)
	}
	return nil
}
