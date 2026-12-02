package config

import "testing"

func TestRedisConfig(t *testing.T) {
	t.Setenv("TRUSTED_PROXIES", "192.0.2.2,2001:db8::/64")
	t.Setenv("LOGIN_LIMIT_WINDOW", "2s")
	cfg, err := LoadRedis()
	if err != nil || len(cfg.TrustedProxies) != 2 {
		t.Fatal("valid config rejected")
	}
	for _, tc := range [][2]string{{"REDIS_PORT", "65536"}, {"LOGIN_IP_LIMIT", "0"}, {"LOGIN_ACCOUNT_LIMIT", "100001"}, {"LOGIN_LIMIT_WINDOW", "500ms"}, {"LOGIN_LIMIT_WINDOW", "25h"}, {"LOGIN_LIMIT_NAMESPACE", "bad:prefix"}, {"TRUSTED_PROXIES", "0.0.0.0/0"}, {"TRUSTED_PROXIES", "::/0"}, {"TRUSTED_PROXIES", "bad"}} {
		t.Run(tc[0]+tc[1], func(t *testing.T) {
			t.Setenv(tc[0], tc[1])
			if _, err := LoadRedis(); err == nil {
				t.Fatal("invalid config accepted")
			}
		})
	}
}
