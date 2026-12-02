package ratelimit

import (
	"crypto/sha256"
	"fmt"
)

func counterKey(namespace, dimension, identity string) string {
	return fmt.Sprintf("supportflow:login:%s:%s:%x", namespace, dimension, sha256.Sum256([]byte(identity)))
}
