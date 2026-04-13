package main

import (
	"log"
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/dongsheng123132/keygate/internal/db"
	"github.com/dongsheng123132/keygate/internal/handler"
	"github.com/dongsheng123132/keygate/internal/middleware"
)

func main() {
	// Init database
	database, err := db.Init(getEnv("DB_PATH", "keygate.db"))
	if err != nil {
		log.Fatal("failed to init db:", err)
	}
	defer database.Close()

	if os.Getenv("GIN_MODE") == "release" {
		gin.SetMode(gin.ReleaseMode)
	}

	// Use gin.New() + explicit middleware instead of gin.Default()
	// to avoid leaking stack traces to clients in production.
	r := gin.New()
	r.Use(gin.Logger())
	r.Use(gin.CustomRecovery(func(c *gin.Context, err any) {
		log.Printf("panic recovered: %v", err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
	}))

	h := handler.New(database)

	// ── Public ──────────────────────────────────────────────
	r.POST("/v1/chat/completions", middleware.Auth(database), h.Proxy)

	// ── Customer API (auth by their own key, balance not required) ──
	customer := r.Group("/api/user", middleware.AuthNoBalance(database))
	{
		customer.GET("/info", h.UserInfo)
		customer.POST("/recharge", h.Recharge)
	}

	// ── Admin API (auth by ADMIN_KEY env) ───────────────────
	admin := r.Group("/admin", middleware.AdminAuth())
	{
		admin.POST("/keys", h.CreateKey)
		admin.GET("/keys", h.ListKeys)
		admin.PUT("/keys/:id", h.UpdateKey)
		admin.DELETE("/keys/:id", h.DeleteKey)

		admin.POST("/codes", h.CreateCodes)
		admin.GET("/codes", h.ListCodes)

		admin.GET("/stats", h.Stats)
	}

	// ── Frontend static files ────────────────────────────────
	r.Static("/static", "./web/static")
	r.StaticFile("/", "./web/index.html")
	r.StaticFile("/dashboard", "./web/dashboard.html")
	r.StaticFile("/recharge", "./web/recharge.html")

	addr := getEnv("ADDR", ":3001")
	log.Printf("keygate listening on %s", addr)
	log.Fatal(r.Run(addr))
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
