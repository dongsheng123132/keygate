package handler

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/dongsheng123132/keygate/internal/db"
	"github.com/dongsheng123132/keygate/internal/middleware"
	"github.com/dongsheng123132/keygate/internal/proxy"
)

type Handler struct {
	db *db.DB
}

func New(d *db.DB) *Handler {
	return &Handler{db: d}
}

// ── Proxy ─────────────────────────────────────────────────────

func (h *Handler) Proxy(c *gin.Context) {
	k := middleware.GetKey(c)

	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to read body"})
		return
	}

	var req struct {
		Model  string `json:"model"`
		Stream bool   `json:"stream"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json"})
		return
	}

	provider, err := proxy.GetProvider(req.Model)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	upstream, err := proxy.Forward(provider, body, req.Stream)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "upstream error: " + err.Error()})
		return
	}
	defer upstream.Body.Close()

	for key, vs := range upstream.Header {
		for _, v := range vs {
			c.Header(key, v)
		}
	}
	c.Status(upstream.StatusCode)

	buf, _ := io.ReadAll(upstream.Body)
	var prompt, comp int
	if req.Stream {
		prompt, comp = proxy.StreamUsage(buf)
	} else {
		prompt, comp = proxy.ParseUsage(buf)
	}
	cost := proxy.CalcCost(req.Model, prompt, comp)
	go h.recordUsage(k.ID, req.Model, prompt, comp, cost)
	c.Writer.Write(buf)
}

func (h *Handler) recordUsage(keyID int64, model string, prompt, comp int, cost float64) {
	if err := h.db.DeductBalance(keyID, cost); err != nil {
		log.Println("deduct balance error:", err)
	}
	if err := h.db.CreateLog(keyID, model, prompt, comp, cost); err != nil {
		log.Println("create log error:", err)
	}
}

// ── Customer ──────────────────────────────────────────────────

func (h *Handler) UserInfo(c *gin.Context) {
	k := middleware.GetKey(c)
	c.JSON(http.StatusOK, gin.H{
		"name":    k.Name,
		"balance": k.Balance,
		"used":    k.Used,
		"enabled": k.Enabled,
	})
}

func (h *Handler) Recharge(c *gin.Context) {
	k := middleware.GetKey(c)
	var req struct {
		Code string `json:"code" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "code required"})
		return
	}
	amount, err := h.db.UseCode(req.Code, k.Key)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid or already used code"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if err := h.db.AddBalance(k.Key, amount); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"recharged": amount, "message": "success"})
}

// ── Admin: Keys ───────────────────────────────────────────────

func (h *Handler) CreateKey(c *gin.Context) {
	var req struct {
		Name    string  `json:"name"`
		Balance float64 `json:"balance"`
		RPM     int     `json:"rpm"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	keyStr := "kg-" + uuid.New().String()
	k, err := h.db.CreateKey(keyStr, req.Name, req.Balance, req.RPM)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, k)
}

func (h *Handler) ListKeys(c *gin.Context) {
	keys, err := h.db.ListKeys()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, keys)
}

func (h *Handler) UpdateKey(c *gin.Context) {
	id, err := parseID(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	var req struct {
		Name    string  `json:"name"`
		Balance float64 `json:"balance"`
		RPM     int     `json:"rpm"`
		Enabled *bool   `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	if err := h.db.UpdateKey(id, req.Name, req.Balance, req.RPM, enabled); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) DeleteKey(c *gin.Context) {
	id, err := parseID(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	if err := h.db.DeleteKey(id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// ── Admin: Codes ──────────────────────────────────────────────

func (h *Handler) CreateCodes(c *gin.Context) {
	var req struct {
		Amount int     `json:"amount" binding:"required"`
		Value  float64 `json:"value" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Amount > 100 {
		req.Amount = 100
	}
	codes := make([]string, 0, req.Amount)
	for i := 0; i < req.Amount; i++ {
		code := generateCode()
		if _, err := h.db.CreateCode(code, req.Value); err != nil {
			continue
		}
		codes = append(codes, code)
	}
	c.JSON(http.StatusOK, gin.H{"codes": codes, "value": req.Value})
}

func (h *Handler) ListCodes(c *gin.Context) {
	codes, err := h.db.ListCodes()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, codes)
}

// ── Admin: Stats ──────────────────────────────────────────────

func (h *Handler) Stats(c *gin.Context) {
	stats, err := h.db.GetStats()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, stats)
}

// ── Helpers ───────────────────────────────────────────────────

func parseID(s string) (int64, error) {
	if s == "" {
		return 0, fmt.Errorf("invalid id")
	}
	var id int64
	for _, ch := range s {
		if ch < '0' || ch > '9' {
			return 0, fmt.Errorf("invalid id")
		}
		id = id*10 + int64(ch-'0')
	}
	return id, nil
}

func generateCode() string {
	id := uuid.New().String()
	clean := strings.ReplaceAll(id, "-", "")
	if len(clean) > 16 {
		clean = clean[:16]
	}
	return "KG-" + strings.ToUpper(clean)
}
