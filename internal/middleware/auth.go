package middleware

import (
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/dongsheng123132/keygate/internal/db"
)

const keyCtx = "key"

// rpmTracker tracks per-key request counts for rate limiting.
type rpmTracker struct {
	mu      sync.Mutex
	counts  map[int64]*window
}

type window struct {
	count int
	reset time.Time
}

var rpm = &rpmTracker{counts: make(map[int64]*window)}

func (r *rpmTracker) allow(keyID int64, limit int) bool {
	if limit <= 0 {
		return true // 0 = unlimited
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	now := time.Now()
	w, ok := r.counts[keyID]
	if !ok || now.After(w.reset) {
		r.counts[keyID] = &window{count: 1, reset: now.Add(time.Minute)}
		return true
	}
	if w.count >= limit {
		return false
	}
	w.count++
	return true
}

func Auth(d *db.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		k, ok := authenticate(c, d)
		if !ok {
			return
		}
		if k.Balance <= 0 {
			c.AbortWithStatusJSON(http.StatusPaymentRequired, gin.H{"error": "insufficient balance"})
			return
		}
		// RPM rate limiting
		if !rpm.allow(k.ID, k.RPM) {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "rate limit exceeded"})
			return
		}
		c.Set(keyCtx, k)
		c.Next()
	}
}

// AuthNoBalance authenticates the key but does not require positive balance.
// Used for /api/user/info and /api/user/recharge so users can log in and top up.
func AuthNoBalance(d *db.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		k, ok := authenticate(c, d)
		if !ok {
			return
		}
		c.Set(keyCtx, k)
		c.Next()
	}
}

func authenticate(c *gin.Context, d *db.DB) (*db.Key, bool) {
	token := extractToken(c)
	if token == "" {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing api key"})
		return nil, false
	}
	k, err := d.GetKeyByValue(token)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid api key"})
		return nil, false
	}
	return k, true
}

func AdminAuth() gin.HandlerFunc {
	adminKey := os.Getenv("ADMIN_KEY")
	return func(c *gin.Context) {
		if adminKey == "" {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "ADMIN_KEY not set"})
			return
		}
		if len(adminKey) < 16 {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "ADMIN_KEY too short, must be at least 16 characters"})
			return
		}
		token := extractToken(c)
		if token != adminKey {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid admin key"})
			return
		}
		c.Next()
	}
}

func GetKey(c *gin.Context) *db.Key {
	k, _ := c.Get(keyCtx)
	if k == nil {
		return nil
	}
	return k.(*db.Key)
}

func extractToken(c *gin.Context) string {
	auth := c.GetHeader("Authorization")
	if strings.HasPrefix(auth, "Bearer ") {
		return strings.TrimPrefix(auth, "Bearer ")
	}
	return ""
}
