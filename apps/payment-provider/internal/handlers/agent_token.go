package handlers

import (
	"crypto/subtle"
	"log"
	"net/http"
	"strings"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/models"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/services"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/validations"
	"github.com/gin-gonic/gin"
)

func RegisterTokenRoutes(router *gin.Engine, service *services.TokenService, adminKey string) {
	router.POST("/api/v1/agent-tokens", createAgentTokenHandler(service, adminKey))
}

func createAgentTokenHandler(service *services.TokenService, adminKey string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if adminKey == "" {
			ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "agent token issuance is not configured"})
			return
		}
		providedKey := ctx.GetHeader("X-Payment-Admin-Key")
		if subtle.ConstantTimeCompare([]byte(providedKey), []byte(adminKey)) != 1 {
			ctx.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}

		var req models.CreateAgentTokenRequest
		if err := ctx.ShouldBindJSON(&req); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
			return
		}
		req.AgentID = strings.TrimSpace(req.AgentID)
		if err := validations.ValidateCreateAgentTokenRequest(req); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		response, err := service.CreateAgentToken(ctx.Request.Context(), req)
		if err != nil {
			internalError(ctx, err)
			return
		}
		ctx.JSON(http.StatusCreated, response)
	}
}

func internalError(ctx *gin.Context, err error) {
	log.Printf("payment provider request failed: %v", err)
	ctx.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
}
