package handlers

import (
	"encoding/json"
	"io"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"

	"payments-service/models"
	"payments-service/services"
)

type WebhookHandler struct {
	paymentService  *services.PaymentService
	razorpayService *services.RazorpayService
	webhookSecret   string
}

func NewWebhookHandler(paymentService *services.PaymentService, razorpayService *services.RazorpayService, webhookSecret string) *WebhookHandler {
	return &WebhookHandler{
		paymentService:  paymentService,
		razorpayService: razorpayService,
		webhookSecret:   webhookSecret,
	}
}

func (h *WebhookHandler) HandleWebhook(c *gin.Context) {
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error: "failed to read request body",
			Code:  "BODY_READ_ERROR",
		})
		return
	}

	if h.webhookSecret != "" {
		signature := c.GetHeader("X-Razorpay-Signature")
		if signature == "" {
			c.JSON(http.StatusUnauthorized, models.ErrorResponse{
				Error: "missing X-Razorpay-Signature header",
				Code:  "MISSING_SIGNATURE",
			})
			return
		}

		if !h.razorpayService.VerifyWebhookSignature(body, signature, h.webhookSecret) {
			log.Printf("webhook: invalid signature rejected")
			c.JSON(http.StatusUnauthorized, models.ErrorResponse{
				Error: "invalid webhook signature",
				Code:  "INVALID_SIGNATURE",
			})
			return
		}
	} else {
		log.Println("warning: WEBHOOK_SECRET not set, skipping signature verification")
	}

	var payload models.WebhookPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error: "invalid webhook payload",
			Code:  "INVALID_PAYLOAD",
		})
		return
	}

	log.Printf("webhook: event=%s", payload.Event)

	if payload.Payload.Payment != nil {
		entity := &payload.Payload.Payment.Entity
		if err := h.paymentService.ProcessWebhookPayment(c.Request.Context(), payload.Event, entity); err != nil {
			log.Printf("webhook: processing error event=%s err=%v", payload.Event, err)
			// Return 200 to prevent Razorpay from retrying — error is logged
			c.JSON(http.StatusOK, gin.H{"status": "error_logged"})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
