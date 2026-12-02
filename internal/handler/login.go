package handler

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"strconv"
	"time"

	"github.com/Planck-code/SupportFlow-AI/internal/auth"
	"github.com/Planck-code/SupportFlow-AI/internal/dto"
	"github.com/Planck-code/SupportFlow-AI/internal/middleware"
	"github.com/Planck-code/SupportFlow-AI/internal/service"
	"github.com/gin-gonic/gin"
)

type LoginService interface {
	Login(context.Context, string, string) (string, error)
}

type LoginLimiter interface {
	Check(context.Context, string, string) (time.Duration, error)
}

func admit(c *gin.Context, limit LoginLimiter, dimension, identity string) bool {
	if limit == nil {
		writeError(c, 503, "login_unavailable", "login temporarily unavailable")
		return false
	}
	wait, err := limit.Check(c.Request.Context(), dimension, identity)
	if err != nil || wait < 0 {
		writeError(c, 503, "login_unavailable", "login temporarily unavailable")
		return false
	}
	if wait == 0 {
		return true
	}
	c.Header("Retry-After", strconv.FormatInt(int64((wait+time.Second-1)/time.Second), 10))
	writeError(c, 429, "rate_limited", "too many login attempts")
	return false
}
func LoginUser(login LoginService, limit LoginLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		ip, err := netip.ParseAddr(c.ClientIP())
		if err != nil {
			writeError(c, 503, "login_unavailable", "login temporarily unavailable")
			return
		}
		if !admit(c, limit, "ip", ip.WithZone("").Unmap().String()) {
			return
		}
		var request dto.LoginRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			writeError(c, 400, "invalid_input", "email and credentials are required JSON strings")
			return
		}
		email, err := service.NormalizeEmail(request.Email)
		if err != nil {
			writeError(c, 400, "invalid_input", err.Error())
			return
		}
		if !admit(c, limit, "account", email) {
			return
		}
		if request.Password == "" {
			writeError(c, 400, "invalid_input", "email and credentials are required JSON strings")
			return
		}
		token, err := login.Login(c.Request.Context(), email, request.Password)
		switch {
		case errors.Is(err, service.ErrInvalidInput):
			writeError(c, 400, "invalid_input", err.Error())
		case errors.Is(err, service.ErrInvalidCredentials):
			writeError(c, 401, "invalid_credentials", "invalid email or credentials")
		case err != nil:
			middleware.DatabaseError(c, err)
		default:
			c.Header("Cache-Control", "no-store")
			c.JSON(http.StatusOK, dto.LoginResponse{AccessToken: token, TokenType: "Bearer", ExpiresIn: int64(auth.AccessTokenLifetime.Seconds())})
		}
	}
}
