package middleware

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"

	"github.com/Planck-code/SupportFlow-AI/internal/config"
	"github.com/gin-gonic/gin"
)

// A supplementary Unicode scalar may need twelve bytes as a JSON surrogate pair.
const MaxBodyBytes = 128 << 10

func RequestLimits(c *gin.Context) {
	budget := config.RequestTimeout
	if c.Request.Method == http.MethodPost && c.FullPath() == "/api/v1/tickets/:id/ai-runs" {
		budget += 2*config.DefaultQueryTimeout + config.MaxModelTimeout + config.FinalizeTimeout
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), budget)
	defer cancel()
	c.Request = c.Request.WithContext(ctx)
	// Validate the entire bounded body before decoding: a valid prefix followed by
	// oversized chunked padding must never reach a mutating handler.
	if c.Request.Body != nil && c.Request.Body != http.NoBody {
		if c.Request.ContentLength > MaxBodyBytes {
			bodyFailure(c, 413, "body_too_large")
			return
		}
		data, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, MaxBodyBytes))
		if err != nil {
			var large *http.MaxBytesError
			var timeout net.Error
			switch {
			case errors.As(err, &large):
				bodyFailure(c, 413, "body_too_large")
			case errors.As(err, &timeout) && timeout.Timeout():
				bodyFailure(c, 408, "request_timeout")
			default:
				bodyFailure(c, 400, "invalid_body")
			}
			return
		}
		c.Request.Body = io.NopCloser(bytes.NewReader(data))
	}
	c.Next()
}

func bodyFailure(c *gin.Context, status int, code string) {
	c.Set("failure_code", code)
	c.AbortWithStatusJSON(status, gin.H{"code": code, "message": http.StatusText(status), "request_id": c.GetString("request_id")})
}
