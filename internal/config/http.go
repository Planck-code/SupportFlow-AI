package config

import (
	"fmt"
	"time"
)

const MaxModelTimeout = 20 * time.Second
const DefaultQueryTimeout = 2 * time.Second
const RequestTimeout = 10 * time.Second
const FinalizeTimeout = 3 * time.Second

type HTTP struct {
	ReadHeader, Read, Write, Idle time.Duration
	Shutdown, Query               time.Duration
}

func LoadHTTP() (HTTP, error) {
	var h HTTP
	for _, f := range []struct {
		key, fallback string
		dest          *time.Duration
	}{
		{"HTTP_READ_HEADER_TIMEOUT", "5s", &h.ReadHeader},
		{"HTTP_READ_TIMEOUT", "10s", &h.Read},
		{"HTTP_WRITE_TIMEOUT", "40s", &h.Write},
		{"HTTP_IDLE_TIMEOUT", "60s", &h.Idle},
		{"SHUTDOWN_TIMEOUT", "45s", &h.Shutdown},
		{"DB_QUERY_TIMEOUT", DefaultQueryTimeout.String(), &h.Query},
	} {
		v, err := envDuration(f.key, f.fallback)
		if err != nil {
			return HTTP{}, err
		}
		*f.dest = v
	}
	if h.ReadHeader > h.Read || h.Read > RequestTimeout {
		return HTTP{}, fmt.Errorf("HTTP_READ_HEADER_TIMEOUT must fit HTTP_READ_TIMEOUT, at most 10s")
	}
	if h.Query > DefaultQueryTimeout {
		return HTTP{}, fmt.Errorf("DB_QUERY_TIMEOUT must be at most 2s")
	}
	// Body read, authentication, snapshot, model call, terminal write/read, response slack.
	minWrite := h.Read + 2*h.Query + MaxModelTimeout + FinalizeTimeout + time.Second
	if h.Write < minWrite || h.Write > 50*time.Second {
		return HTTP{}, fmt.Errorf("HTTP_WRITE_TIMEOUT must be between %s and 50s", minWrite)
	}
	if h.Shutdown <= 5*time.Second || h.Shutdown > 55*time.Second {
		return HTTP{}, fmt.Errorf("SHUTDOWN_TIMEOUT must exceed 5s and be at most 55s")
	}
	return h, nil
}
