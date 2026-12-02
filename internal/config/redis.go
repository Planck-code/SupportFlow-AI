package config

import (
	"fmt"
	"net/netip"
	"os"
	"regexp"
	"strings"
	"time"
)

type Redis struct {
	Host, Password, Namespace   string
	Port, IPLimit, AccountLimit int
	Window                      time.Duration
	TrustedProxies              []string
}

func LoadRedis() (Redis, error) {
	c := Redis{Host: envDefault("REDIS_HOST", "127.0.0.1"), Password: os.Getenv("REDIS_PASSWORD"), Namespace: envDefault("LOGIN_LIMIT_NAMESPACE", "default")}
	if strings.TrimSpace(c.Host) == "" || !regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`).MatchString(c.Namespace) {
		return Redis{}, fmt.Errorf("invalid REDIS_HOST or LOGIN_LIMIT_NAMESPACE")
	}
	var err error
	if c.Port, err = envInt("REDIS_PORT", "6379", 1, 65535); err != nil {
		return Redis{}, err
	}
	if c.IPLimit, err = envInt("LOGIN_IP_LIMIT", "30", 1, 100000); err != nil {
		return Redis{}, err
	}
	if c.AccountLimit, err = envInt("LOGIN_ACCOUNT_LIMIT", "5", 1, 100000); err != nil {
		return Redis{}, err
	}
	if c.Window, err = envDuration("LOGIN_LIMIT_WINDOW", "60s"); err != nil || c.Window < time.Second || c.Window > 24*time.Hour {
		return Redis{}, fmt.Errorf("LOGIN_LIMIT_WINDOW must be between 1s and 24h")
	}
	if proxies := os.Getenv("TRUSTED_PROXIES"); proxies != "" {
		for _, raw := range strings.Split(proxies, ",") {
			s := strings.TrimSpace(raw)
			ip, e := netip.ParseAddr(s)
			if e != nil {
				p, e := netip.ParsePrefix(s)
				if e != nil || p.Bits() == 0 || p.Addr().Is4In6() {
					return Redis{}, fmt.Errorf("invalid TRUSTED_PROXIES")
				}
			} else if ip.Zone() != "" || ip.Is4In6() {
				return Redis{}, fmt.Errorf("invalid TRUSTED_PROXIES")
			}
			c.TrustedProxies = append(c.TrustedProxies, s)
		}
	}
	return c, nil
}
