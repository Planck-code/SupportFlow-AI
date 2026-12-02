package config

import (
	"testing"
	"time"
)

func TestHTTPTimeouts(t *testing.T) {
	defaults := map[string]string{"HTTP_READ_HEADER_TIMEOUT": "5s", "HTTP_READ_TIMEOUT": "10s", "HTTP_WRITE_TIMEOUT": "40s", "HTTP_IDLE_TIMEOUT": "60s", "DB_QUERY_TIMEOUT": "2s", "SHUTDOWN_TIMEOUT": "45s"}
	for key, v := range defaults {
		t.Setenv(key, v)
	}
	h, err := LoadHTTP()
	if err != nil || h.Write != 40*time.Second {
		t.Fatal("default budgets rejected")
	}
	for key, values := range map[string][]string{"HTTP_READ_HEADER_TIMEOUT": {"11s"}, "HTTP_READ_TIMEOUT": {"0s", "12s"}, "HTTP_WRITE_TIMEOUT": {"37s", "51s"}, "HTTP_IDLE_TIMEOUT": {"", "-1s"}, "DB_QUERY_TIMEOUT": {"invalid", "3s"}, "SHUTDOWN_TIMEOUT": {"5s", "56s"}} {
		for _, v := range values {
			t.Run(key+v, func(t *testing.T) {
				t.Setenv(key, v)
				if _, err := LoadHTTP(); err == nil {
					t.Fatal("invalid timeout accepted")
				}
			})
		}
	}
	t.Setenv("AI_TIMEOUT", "21s")
	t.Setenv("AI_MODEL", "fixture")
	t.Setenv("AI_API_KEY", "fixture")
	t.Setenv("AI_BASE_URL", "http://localhost")
	if _, err := LoadAI(); err == nil {
		t.Fatal("accepted long model budget")
	}
}
