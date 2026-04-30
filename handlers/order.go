package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"payments-service/models"
	"payments-service/services"
)

type OrderHandler struct {
	paymentService *services.PaymentService
}

func NewOrderHandler(paymentService *services.PaymentService) *OrderHandler {
	return &OrderHandler{paymentService: paymentService}
}

func (h *OrderHandler) CreateOrder(c *gin.Context) {
	var req models.CreateOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error: err.Error(),
			Code:  "INVALID_REQUEST",
		})
		return
	}

	order, err := h.paymentService.CreateOrder(c.Request.Context(), &req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{
			Error: err.Error(),
			Code:  "ORDER_CREATE_FAILED",
		})
		return
	}

	c.JSON(http.StatusCreated, models.SuccessResponse{
		Message: "order created",
		Data:    order,
	})
}
