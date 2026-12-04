package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// AttemptLimit applies an in-memory per-peer budget over a rolling one-minute window.
func AttemptLimit(maxAttempts int) gin.HandlerFunc {
	var mu sync.Mutex
	attempts := make(map[string]int)
	var reset time.Time
	return func(c *gin.Context) {
		now := time.Now()
		peer := c.RemoteIP()

		mu.Lock()
		if !now.Before(reset) {
			clear(attempts)
			reset = now.Add(time.Minute)
		}
		// Bound memory even when the peer population is large.
		used, exists := attempts[peer]
		allowed := used < maxAttempts && (exists || len(attempts) < 10000)
		if allowed {
			attempts[peer]++
		}
		retryAfter := 1 + int(reset.Sub(now)/time.Second)
		mu.Unlock()

		if !allowed {
			c.Header("Retry-After", strconv.Itoa(retryAfter))
			WriteProblemKind(c, http.StatusTooManyRequests, "rate-limited", "Try again later", "Wait before trying again.")
			return
		}

		c.Next()
	}
}

// WriteRetryAfter adds the Retry-After header when the rate-limit error supplies one.
func WriteRetryAfter(c *gin.Context, err error) {
	var retry interface{ RetryAfterSeconds() int }
	if errors.As(err, &retry) {
		c.Header("Retry-After", strconv.Itoa(retry.RetryAfterSeconds()))
	}
	WriteProblemKind(c, http.StatusTooManyRequests, "rate-limited", "Try again later", "Wait before trying again.")
}
