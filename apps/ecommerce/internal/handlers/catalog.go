package handlers

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/ecommerce/internal/models"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/ecommerce/internal/repository"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/ecommerce/internal/services"
	"github.com/gin-gonic/gin"
)

func RegisterCatalogRoutes(router *gin.Engine, service *services.CatalogService) {
	api := router.Group("/api/v1")
	api.GET("/shops", listShopsHandler(service))
	api.POST("/shops", createShopHandler(service))
	api.GET("/products", listProductsHandler(service))
	api.POST("/products", createProductHandler(service))
}

func listShopsHandler(service *services.CatalogService) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		shops, err := service.ListShops(ctx.Request.Context())
		if err != nil {
			internalError(ctx, err)
			return
		}
		ctx.JSON(http.StatusOK, shops)
	}
}

func createShopHandler(service *services.CatalogService) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		var req models.CreateShopRequest
		if err := ctx.ShouldBindJSON(&req); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
			return
		}
		shop, err := service.CreateShop(ctx.Request.Context(), req)
		if err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(http.StatusCreated, shop)
	}
}

func listProductsHandler(service *services.CatalogService) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		shopID := int64(0)
		if value := ctx.Query("shop_id"); value != "" {
			parsed, err := strconv.ParseInt(value, 10, 64)
			if err != nil || parsed <= 0 {
				ctx.JSON(http.StatusBadRequest, gin.H{"error": "shop_id must be a positive integer"})
				return
			}
			shopID = parsed
		}
		products, err := service.ListProducts(ctx.Request.Context(), shopID, ctx.Query("q"))
		if err != nil {
			internalError(ctx, err)
			return
		}
		ctx.JSON(http.StatusOK, products)
	}
}

func createProductHandler(service *services.CatalogService) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		var req models.CreateProductRequest
		if err := ctx.ShouldBindJSON(&req); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
			return
		}
		product, err := service.CreateProduct(ctx.Request.Context(), req)
		if err != nil {
			if errors.Is(err, repository.ErrShopNotFound) {
				ctx.JSON(http.StatusNotFound, gin.H{"error": "shop not found"})
				return
			}
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(http.StatusCreated, product)
	}
}

func internalError(ctx *gin.Context, err error) {
	log.Printf("catalog request failed: %v", err)
	ctx.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
}
