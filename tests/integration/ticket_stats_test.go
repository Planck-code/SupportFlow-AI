//go:build integration

package integration

import (
	"crypto/rand"
	"fmt"
	"os"
	"os/exec"
	"testing"

	"github.com/Planck-code/SupportFlow-AI/internal/auth"
	"github.com/Planck-code/SupportFlow-AI/internal/model"
)

func TestTicketStatsHTTP(t *testing.T) {
	db, runner := testDatabase(t)
	if err := runner.Up(); err != nil {
		t.Fatal(err)
	}
	secret := rand.Text() + rand.Text()
	jwt, err := auth.NewJWT(secret)
	if err != nil {
		t.Fatal(err)
	}
	base, _ := startTestAPI(t, os.Getenv("TEST_DATABASE_NAME"), "JWT_SECRET="+secret)
	call := liveRequests(t, base+"/api/v1")
	tokens := map[string]string{}
	var agentID uint64
	for _, role := range []string{"admin", "user", "agent"} {
		u := model.User{Email: role + "@example.test", DisplayName: role, PasswordHash: "unused", Role: role}
		if err := db.Create(&u).Error; err != nil {
			t.Fatal(err)
		}
		tokens[role], err = jwt.Issue(u.ID)
		if err != nil {
			t.Fatal(err)
		}
		if role == "agent" {
			agentID = u.ID
		}
	}
	const path = "/admin/ticket-stats"
	check := func(filter string, open, progress, resolved, closed int) {
		t.Helper()
		got := call("GET", path+filter, tokens["admin"], nil, 200)
		want := map[string]int{"total": open + progress + resolved + closed, "open": open, "in_progress": progress, "resolved": resolved, "closed": closed}
		if len(got) != len(want) {
			t.Fatalf("unexpected stats fields %v", got)
		}
		for key, n := range want {
			if got[key] != float64(n) {
				t.Fatalf("filter %q: %v, want %v", filter, got, want)
			}
		}
	}
	check("", 0, 0, 0, 0)
	call("GET", path, "", nil, 401)
	for _, role := range []string{"user", "agent"} {
		call("GET", path, tokens[role], nil, 403)
	}
	for _, q := range []string{"status=open", "page=1", "page_size=10", "x=1", "category=", "category=%zz", "category=invalid", "category=general&category=general", "assignee_id=0", "assignee_id=no", "assignee_id=1&assignee_id=1", "unassigned=false", "unassigned=true&assignee_id=1", "unassigned=true&unassigned=true"} {
		call("GET", path+"?"+q, tokens["admin"], nil, 400)
	}
	for i, category := range []string{"general", "billing", "billing", "technical"} {
		ticket := call("POST", "/tickets", tokens["user"], map[string]string{"title": "Stats fixture", "description": "sample", "category": category}, 201)
		actions := fmt.Sprintf("/tickets/%.0f/", ticket["id"].(float64))
		if i >= 1 {
			call("POST", actions+"claim", tokens["agent"], struct{}{}, 200)
		}
		if i >= 2 {
			call("POST", actions+"resolve", tokens["agent"], struct{}{}, 200)
		}
		if i == 3 {
			check("", 1, 1, 2, 0)
			call("POST", actions+"close", tokens["admin"], struct{}{}, 200)
		}
	}
	check("", 1, 1, 1, 1)
	check("?category=billing", 0, 1, 1, 0)
	check("?unassigned=true", 1, 0, 0, 0)
	check(fmt.Sprintf("?assignee_id=%d&category=technical", agentID), 0, 0, 0, 1)
	check("?category=billing&unassigned=true", 0, 0, 0, 0)
	for _, tc := range []struct {
		role, path string
		want       int
	}{
		{"user", "/tickets?page=2&page_size=2", 4}, {"agent", "/tickets?status=resolved", 1},
		{"agent", "/tickets/queue", 1}, {"admin", "/tickets?assignee_id=" + fmt.Sprint(agentID), 3},
	} {
		got := call("GET", tc.path, tokens[tc.role], nil, 200)
		if got["total"] != float64(tc.want) {
			t.Fatalf("%s: incorrect total %v", tc.path, got["total"])
		}
	}
	if os.Getenv("B2_BROWSER") == "1" {
		cmd := exec.Command("node", "--test", "tests/ticket-stats.test.js")
		cmd.Dir = "../../web"
		cmd.Env = append(os.Environ(), "API_PROXY_TARGET="+base, "B2_TEST_TOKEN="+tokens["admin"])
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("browser check: %v\n%s", err, out)
		}
	}
}
