package handlers

import (
	"crypto/subtle"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/models"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/repository"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/services"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/validations"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func RegisterTokenRoutes(router *gin.Engine, service *services.TokenService, adminKey string) {
	router.POST("/api/v1/agent-tokens", createAgentTokenHandler(service, adminKey))
	router.GET("/api/v1/agent-tokens", listAgentTokensHandler(service, adminKey))
	router.DELETE("/api/v1/agent-tokens/:id", revokeAgentTokenHandler(service, adminKey))
}

func authorizeAdmin(ctx *gin.Context, adminKey string) bool {
	if adminKey == "" {
		ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "agent token administration is not configured"})
		return false
	}
	if subtle.ConstantTimeCompare([]byte(ctx.GetHeader("X-Payment-Admin-Key")), []byte(adminKey)) != 1 {
		ctx.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return false
	}
	return true
}

func listAgentTokensHandler(service *services.TokenService, adminKey string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if !authorizeAdmin(ctx, adminKey) {
			return
		}
		tokens, err := service.ListAgentTokens(ctx.Request.Context())
		if err != nil {
			internalError(ctx, err)
			return
		}
		ctx.JSON(http.StatusOK, tokens)
	}
}

func revokeAgentTokenHandler(service *services.TokenService, adminKey string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if !authorizeAdmin(ctx, adminKey) {
			return
		}
		id, err := uuid.Parse(ctx.Param("id"))
		if err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid token id"})
			return
		}
		if err := service.RevokeAgentToken(ctx.Request.Context(), id); errors.Is(err, repository.ErrAgentTokenNotFound) {
			ctx.JSON(http.StatusNotFound, gin.H{"error": "agent token not found"})
			return
		} else if err != nil {
			internalError(ctx, err)
			return
		}
		ctx.Status(http.StatusNoContent)
	}
}

func createAgentTokenHandler(service *services.TokenService, adminKey string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if !authorizeAdmin(ctx, adminKey) {
			return
		}

		var req models.CreateAgentTokenRequest
		if err := ctx.ShouldBindJSON(&req); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
			return
		}
		req.Currency = strings.ToUpper(strings.TrimSpace(req.Currency))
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
