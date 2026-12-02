package ratelimit

import (
	"strings"
	"testing"
)

func TestKeyIsolation(t *testing.T) {
	key := counterKey("test", "account", "a@example.test")
	if strings.Contains(key, "@") || key == counterKey("test", "account", "b@example.test") || key == counterKey("other", "account", "a@example.test") || key == counterKey("test", "ip", "a@example.test") {
		t.Fatal("key isolation failed")
	}
}
