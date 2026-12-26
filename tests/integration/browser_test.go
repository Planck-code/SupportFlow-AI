//go:build integration && browser

package integration

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Planck-code/SupportFlow-AI/internal/ai"
	"github.com/Planck-code/SupportFlow-AI/internal/repository"
	"github.com/Planck-code/SupportFlow-AI/internal/service"
)

func TestWorkspaceBrowser(t *testing.T) {
	t.Setenv("E2E_LOCAL_MOCK", "1")
	db := migratedDatabase(t)
	password := rand.Text()
	admin, err := service.NewRegistration(repository.NewUsers(db)).CreateStaff(t.Context(), "admin@example.test", password, "Admin", "admin")
	if err != nil {
		t.Fatal("cannot create browser administrator")
	}
	// The API's HTTP transport uses the environment proxy for non-loopback requests.
	var external, calls atomic.Int32
	block := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		external.Add(1)
		w.WriteHeader(http.StatusForbidden)
	}))
	defer block.Close()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Messages []ai.Message }
		if r.URL.Path != "/v1/chat/completions" || json.NewDecoder(r.Body).Decode(&req) != nil || len(req.Messages) != 2 {
			t.Error("unexpected local model request")
			return
		}
		calls.Add(1)
		if strings.Contains(req.Messages[1].Content, "A3 synthetic provider outage") {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		content := `{"category":"billing","summary":"本地模拟摘要","reply_suggestion":"请提供更多问题细节。"}`
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": ai.Message{Role: "assistant", Content: content}}}})
	}))
	defer upstream.Close()
	base, _ := startTestAPI(t, os.Getenv("TEST_DATABASE_NAME"), "AI_BASE_URL="+upstream.URL+"/v1",
		"HTTP_PROXY="+block.URL, "HTTPS_PROXY="+block.URL, "NO_PROXY=127.0.0.1,localhost",
		"AI_API_KEY="+rand.Text(), "AI_MODEL=local-demo", "LOGIN_ACCOUNT_LIMIT=5")
	t.Setenv("E2E_ADMIN_EMAIL", admin.Email)
	t.Setenv("E2E_ADMIN_PASSWORD", password)
	t.Setenv("E2E_MODEL", "local-demo")
	t.Setenv("E2E_LOGIN_OUTAGE", "0")
	t.Setenv("E2E_ACCOUNT_LIMIT", "5")
	runBrowser(t, base, "login-limit", "login429")
	runBrowser(t, base, "workspace", "workspace")
	if calls.Load() != 4 {
		t.Fatalf("expected 3 suggestions and 1 outage from the local model, got %d requests", calls.Load())
	}
	if external.Load() != 0 {
		t.Fatal("unexpected external request from the API")
	}
	t.Logf("model requests: %d loopback, %d external", calls.Load(), external.Load())
}

func TestRedisOutageBrowser(t *testing.T) {
	t.Setenv("E2E_LOCAL_MOCK", "1")
	t.Setenv("E2E_LOGIN_OUTAGE", "1")
	migratedDatabase(t)
	base, _ := startTestAPI(t, os.Getenv("TEST_DATABASE_NAME"))
	runBrowser(t, base, "login-limit", "login503")
}
