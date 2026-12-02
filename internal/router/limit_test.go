package router

import (
	"context"
	"errors"
	"github.com/Planck-code/SupportFlow-AI/internal/handler"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type allowTestLogin struct{}

func (allowTestLogin) Check(context.Context, string, string) (time.Duration, error) { return 0, nil }

type recordLimit struct {
	calls   []string
	reject  string
	failure bool
}

func (l *recordLimit) Check(_ context.Context, dim, id string) (time.Duration, error) {
	l.calls = append(l.calls, dim+"="+id)
	if dim == l.reject {
		if l.failure {
			return 0, errors.New("unavailable")
		}
		return 1001 * time.Millisecond, nil
	}
	return 0, nil
}
func TestLoginAdmissionOrder(t *testing.T) {
	for _, tc := range []struct {
		name, body, deny string
		failure, trust   bool
		status           int
		calls            string
	}{
		{"source before bind", "{", "ip", false, false, 429, "ip=192.0.2.1"},
		{"invalid json", "{", "", false, false, 400, "ip=192.0.2.1"},
		{"invalid email", `{"email":"bad","password":"secret"}`, "", false, false, 400, "ip=192.0.2.1"},
		{"account before credentials", `{"email":" A@EXAMPLE.TEST ","password":"secret"}`, "account", false, false, 429, "ip=192.0.2.1,account=a@example.test"},
		{"trusted proxy", "{", "ip", false, true, 429, "ip=2001:db8::1"},
		{"redis unavailable", "{", "ip", true, false, 503, "ip=192.0.2.1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := &recordLimit{reject: tc.deny, failure: tc.failure}
			// A nil login service makes any unexpected credential lookup fail this test.
			r := New(slog.New(slog.NewTextHandler(io.Discard, nil)), nil, nil, nil, nil, nil, handler.Tickets{}, l)
			if tc.trust {
				if err := r.SetTrustedProxies([]string{"192.0.2.1"}); err != nil {
					t.Fatal(err)
				}
			}
			req := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(tc.body))
			req.RemoteAddr = "[::ffff:192.0.2.1]:1234"
			req.Header.Set("X-Forwarded-For", "2001:db8:0:0::1")
			req.Header.Set("X-Real-IP", "192.0.2.99")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != tc.status || strings.Join(l.calls, ",") != tc.calls {
				t.Fatalf("status=%d calls=%v", w.Code, l.calls)
			}
			if tc.status == 429 && w.Header().Get("Retry-After") != "2" {
				t.Fatal("incorrect Retry-After")
			}
		})
	}
}
