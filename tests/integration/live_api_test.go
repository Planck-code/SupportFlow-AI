//go:build integration

package integration

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
	"time"
)

// Start the actual cmd/api binary against the schema verified by testDatabase.
// The child is stopped before the fixture drops any of its tables.
func startTestAPI(t *testing.T, schema string, extraEnv ...string) (baseURL, logPath string) {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "supportflow-api.exe")
	if out, err := exec.Command("go", "build", "-o", binary, "../../cmd/api").CombinedOutput(); err != nil {
		t.Fatalf("build API: %s", out)
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
	listener.Close()
	cmd := exec.Command(binary)
	cmd.Env = append(os.Environ(), "DB_NAME="+schema, "PORT="+port, "JWT_SECRET="+rand.Text()+rand.Text())
	// Test processes can contact only providers explicitly supplied by the fixture.
	cmd.Env = append(cmd.Env, "AI_BASE_URL=", "AI_API_KEY=", "AI_MODEL=", "AI_TIMEOUT=20s")
	cmd.Env = append(cmd.Env, "LOGIN_LIMIT_NAMESPACE=test-"+rand.Text(), "LOGIN_IP_LIMIT=10000", "LOGIN_ACCOUNT_LIMIT=10000", "LOGIN_LIMIT_WINDOW=60s", "TRUSTED_PROXIES=")
	cmd.Env = append(cmd.Env, extraEnv...)
	logFile, err := os.CreateTemp(t.TempDir(), "api-*.log")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { logFile.Close() })
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	url := "http://127.0.0.1:" + port
	client := http.Client{Timeout: time.Second}
	for i := 0; i < 60; i++ {
		resp, err := client.Get(url + "/readyz")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				return url, logFile.Name()
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("API readiness timeout")
	return "", ""
}

func liveRequests(t *testing.T, base string) func(method, path, token string, input any, want int) map[string]any {
	t.Helper()
	client := http.Client{Timeout: 5 * time.Second}
	return func(method, path, token string, input any, want int) map[string]any {
		t.Helper()
		data, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		req, err := http.NewRequest(method, base+path, bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != want {
			t.Fatalf("%s %s returned %d, want %d", method, path, resp.StatusCode, want)
		}
		var m map[string]any
		if json.Unmarshal(raw, &m) != nil {
			t.Fatal("invalid JSON response")
		}
		if want >= 400 && (m["request_id"] != resp.Header.Get("X-Request-ID") || m["request_id"] == "" || len(m) != 3) {
			t.Fatal("invalid error envelope")
		}
		return m
	}
}

// Run Vite preview against this test's API, never a previously configured demo.
func runBrowser(t *testing.T, base, suite string, cases ...string) {
	t.Helper()
	cmd := exec.Command("node", "--test", "--test-reporter=tap", "tests/"+suite+".test.js")
	cmd.Dir = "../../web"
	cmd.Env = append(os.Environ(), "API_PROXY_TARGET="+base, "E2E_URL=", "E2E_SCREENSHOTS=")
	out, err := cmd.CombinedOutput()
	// Playwright diagnostics can include form values. Report only case IDs and source locations.
	if bytes.Contains(out, []byte("Cannot launch browser")) {
		t.Fatal("Cannot launch browser. Install it and check E2E_BROWSER.")
	}
	for _, name := range cases {
		// TAP also prints "ok" for skipped tests. Do not count directives as passes.
		passed := regexp.MustCompile("(?m)^ok [0-9]+ - " + regexp.QuoteMeta(name) + ":[^#\\r\\n]+\\r?$")
		if !passed.Match(out) {
			details := regexp.MustCompile(`[\w.-]+\.test\.js:\d+:\d+|\w+Error|\w+\.\w+: Timeout \d+ms|ERR_[A-Z_]+`).FindAll(out, 8)
			t.Errorf("failed, missing or skipped browser case %s %s", name, details)
			continue
		}
		t.Logf("browser PASS %s", name)
	}
	if err != nil {
		t.Fatalf("browser suite %s: %v", suite, err)
	}
}
