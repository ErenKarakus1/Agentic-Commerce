package handlers

import (
	"errors"
	"log"
	"net/http"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/llm"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/models"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/services"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/validations"
	"github.com/gin-gonic/gin"
)

func RegisterRoutes(router *gin.Engine, service *services.AgentService) {
	router.POST("/api/v1/search", searchHandler(service))
}

func searchHandler(service *services.AgentService) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		var req models.SearchRequest
		if err := ctx.ShouldBindJSON(&req); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
			return
		}
		if err := validations.ValidateSearchRequest(req); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		response, err := service.Search(ctx.Request.Context(), req)
		if err != nil {
			switch {
			case errors.Is(err, services.ErrSearchNotConfigured):
				ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "natural-language search is not configured"})
			case errors.Is(err, llm.ErrRefusal):
				ctx.JSON(http.StatusBadRequest, gin.H{"error": "the request could not be interpreted as a product search"})
			default:
				log.Printf("agent search failed: %v", err)
				ctx.JSON(http.StatusBadGateway, gin.H{"error": "agent could not complete the product search"})
			}
			return
		}
		ctx.JSON(http.StatusOK, response)
	}
}
