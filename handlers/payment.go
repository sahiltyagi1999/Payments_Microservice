package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"payments-service/models"
	"payments-service/services"
)

type PaymentHandler struct {
	paymentService *services.PaymentService
}

func NewPaymentHandler(paymentService *services.PaymentService) *PaymentHandler {
	return &PaymentHandler{paymentService: paymentService}
}

func (h *PaymentHandler) VerifyPayment(c *gin.Context) {
	var req models.VerifyPaymentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error: err.Error(),
			Code:  "INVALID_REQUEST",
		})
		return
	}

	result, err := h.paymentService.VerifyPayment(c.Request.Context(), &req)
	if err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error: err.Error(),
			Code:  "VERIFICATION_FAILED",
		})
		return
	}

	c.JSON(http.StatusOK, result)
}

func (h *PaymentHandler) GetPaymentStatus(c *gin.Context) {
	orderID := c.Param("order_id")
	if orderID == "" {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error: "order_id is required",
			Code:  "MISSING_ORDER_ID",
		})
		return
	}

	status, err := h.paymentService.GetPaymentStatus(c.Request.Context(), orderID)
	if err != nil {
		c.JSON(http.StatusNotFound, models.ErrorResponse{
			Error: err.Error(),
			Code:  "ORDER_NOT_FOUND",
		})
		return
	}

	c.JSON(http.StatusOK, models.SuccessResponse{
		Message: "payment status fetched",
		Data:    status,
	})
}
