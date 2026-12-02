package middleware

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

func TestRequestLimits(t *testing.T) {
	r := gin.New()
	r.Use(RequestLimits)
	r.POST("/api/v1/tickets/:id/ai-runs", func(c *gin.Context) {
		d, ok := c.Request.Context().Deadline()
		if !ok || time.Until(d) < 20*time.Second {
			t.Error("model given short deadline")
		}
		c.Status(201)
	})
	r.POST("/tickets", func(c *gin.Context) {
		var ticket struct{ Title, Description string }
		if err := c.ShouldBindJSON(&ticket); err != nil || utf8.RuneCountInString(ticket.Title) != 120 || utf8.RuneCountInString(ticket.Description) != 10000 {
			t.Error("escaped Unicode boundary not preserved")
		}
		d, ok := c.Request.Context().Deadline()
		if !ok || time.Until(d) > 10*time.Second {
			t.Error("missing business deadline")
		}
		c.Status(201)
	})
	surrogate := "\\ud83d\\ude00"
	largest := `{"title":"` + strings.Repeat(surrogate, 120) + `","description":"` + strings.Repeat(surrogate, 10000) + `","category":"technical"}`
	for _, tc := range []struct {
		path, body string
		length     int64
		want       int
	}{
		{"/tickets", strings.Repeat("x", MaxBodyBytes+1), -1, 413}, {"/tickets", "", MaxBodyBytes + 1, 413},
		{"/tickets", largest, -1, 201}, {"/api/v1/tickets/1/ai-runs", "{}", 2, 201},
	} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", tc.path, strings.NewReader(tc.body))
		req.ContentLength = tc.length
		r.ServeHTTP(w, req)
		if w.Code != tc.want {
			t.Fatalf("body length %d: status %d", tc.length, w.Code)
		}
	}
}
