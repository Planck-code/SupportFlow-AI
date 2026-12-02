//go:build integration

package integration

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"github.com/Planck-code/SupportFlow-AI/internal/config"
	"github.com/Planck-code/SupportFlow-AI/internal/ratelimit"
	"net/http"
	"os"
	"strconv"
	"testing"
	"time"
)

func testLoginLimiter(t *testing.T, pool *sql.DB) *ratelimit.Limiter {
	t.Helper()
	c, err := config.LoadRedis()
	if err != nil {
		t.Fatal(err)
	}
	c.Namespace = "test-" + rand.Text()
	c.IPLimit = 10000
	c.AccountLimit = 10000
	l := ratelimit.New(c, pool)
	t.Cleanup(func() { l.Close() })
	return l
}

func TestLoginLimitLive(t *testing.T) {
	db, m := testDatabase(t)
	if err := m.Up(); err != nil {
		t.Fatal(err)
	}
	assertVersion(t, m, latestVersion)
	var equal int
	if err := db.Raw("SELECT _utf8mb4'café' COLLATE utf8mb4_0900_ai_ci = _utf8mb4'cafe'").Scan(&equal).Error; err != nil || equal != 1 {
		t.Fatal("unexpected collation")
	}
	schema := os.Getenv("TEST_DATABASE_NAME")
	base, _ := startTestAPI(t, schema, "LOGIN_ACCOUNT_LIMIT=2", "LOGIN_LIMIT_WINDOW=4s", "TRUSTED_PROXIES=127.0.0.1")
	call := liveRequests(t, base+"/api/v1")
	password := rand.Text()
	call("POST", "/auth/register", "", map[string]string{"email": "cafe@example.test", "password": password, "display_name": "B1"}, 201)
	client := http.Client{Timeout: 5 * time.Second}
	type result struct{ code, wait int }
	post := func(url, email, source string) result {
		data, _ := json.Marshal(map[string]string{"email": email, "password": password})
		req, err := http.NewRequestWithContext(context.Background(), "POST", url+"/api/v1/auth/login", bytes.NewReader(data))
		if err != nil {
			return result{}
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", source)
		resp, err := client.Do(req)
		if err != nil {
			return result{}
		}
		defer resp.Body.Close()
		wait, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
		return result{resp.StatusCode, wait}
	}
	for _, account := range []struct {
		email, variant string
		allowed        int
	}{{"cafe@example.test", " CAFÉ@Example.Test ", 200}, {"missing@example.test", " MISSING@Example.Test ", 401}} {
		results := make(chan result, 8)
		for i := 0; i < 8; i++ {
			email := account.email
			if i%2 == 0 {
				email = account.variant
			}
			go func(i int) { results <- post(base, email, fmt.Sprintf("192.0.2.%d", i+1)) }(i)
		}
		admitted := 0
		for range 8 {
			r := <-results
			switch r.code {
			case account.allowed:
				admitted++
			case 429:
				if r.wait < 1 || r.wait > 4 {
					t.Fatal("bad retry delay")
				}
			default:
				t.Fatalf("unexpected status %d", r.code)
			}
		}
		if admitted != 2 {
			t.Fatalf("admitted %d", admitted)
		}
	}
	time.Sleep(4100 * time.Millisecond)
	if r := post(base, "cafe@example.test", "192.0.2.1"); r.code != 200 {
		t.Fatal("window did not reopen")
	}
	// Use a compatibility letter added after the older Go collation tables.
	// An unknown address and the subsequently registered alias retain one budget.
	edge, _ := startTestAPI(t, schema, "LOGIN_ACCOUNT_LIMIT=1")
	const canonical = "\u026b@example.test"
	const alias = "\uab5e@example.test"
	if err := db.Raw("SELECT CONVERT(? USING utf8mb4) COLLATE utf8mb4_0900_ai_ci = CONVERT(? USING utf8mb4)", canonical, alias).Scan(&equal).Error; err != nil || equal != 1 {
		t.Fatal("fixture must compare equal under users.email collation")
	}
	if r := post(edge, alias, "192.0.2.1"); r.code != 401 {
		t.Fatalf("unknown alias status=%d", r.code)
	}
	liveRequests(t, edge+"/api/v1")("POST", "/auth/register", "", map[string]string{"email": canonical, "password": password, "display_name": "Unicode"}, 201)
	if r := post(edge, canonical, "192.0.2.1"); r.code != 429 {
		t.Fatalf("registration or alias split the budget: status=%d", r.code)
	}
	direct, _ := startTestAPI(t, schema, "LOGIN_IP_LIMIT=1")
	if post(direct, "invalid", "192.0.2.1").code != 400 || post(direct, "cafe@example.test", "192.0.2.2").code != 429 {
		t.Fatal("untrusted forwarding changed source budget")
	}
}
