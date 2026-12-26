//go:build integration && b2bench

package integration

import (
	"database/sql"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	// This historical comparison isolates the index added in v6, even after later migrations.
	b2Baseline     = 5
	b2Candidate    = 6
	summaryColumns = "id, requester_id, assignee_id, title, category, priority, status, created_at, updated_at"
)

// testDatabase grants ownership only after checking the dedicated schema is empty.
func TestB2Benchmark(t *testing.T) {
	db, runner := testDatabase(t)
	if err := runner.Migrate(b2Baseline); err != nil {
		t.Fatal(err)
	}
	assertVersion(t, runner, b2Baseline)
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	n, err := strconv.Atoi(os.Getenv("B2_ROWS"))
	if err != nil || n < 1000 || n > 1000000 {
		t.Fatal("B2_ROWS must be 1000..1000000")
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO users(id,email,password_hash,display_name,role)
 WITH RECURSIVE seq(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM seq WHERE i<120)
 SELECT i,CONCAT('bench',i,'@example.test'),'unused',CONCAT('Synthetic ',i),IF(i<=100,'user','agent') FROM seq`)
	for offset := 0; offset < n; offset += 1000 {
		exec(`INSERT INTO tickets(requester_id,assignee_id,title,description,category,status,created_at,updated_at)
 WITH RECURSIVE batch(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM batch WHERE i<?),
 sample AS (SELECT i+? AS j FROM batch),
 labels AS (SELECT j,MOD(CRC32(CONCAT(j,':status')),100) AS s,
 TIMESTAMPADD(SECOND,MOD(CRC32(CONCAT(j,':time')),20000),'2025-01-01') AS ts FROM sample)
 SELECT 1+MOD(CRC32(CONCAT(j,':user')),100),IF(s<22,NULL,101+MOD(CRC32(CONCAT(j,':agent')),20)),
 CONCAT('Synthetic ticket ',j),REPEAT('synthetic ',20),ELT(1+MOD(CRC32(CONCAT(j,':category')),4),'general','billing','technical','account'),
 CASE WHEN s<22 THEN 'open' WHEN s<52 THEN 'in_progress' WHEN s<70 THEN 'resolved' ELSE 'closed' END,ts,ts FROM labels`, min(1000, n-offset), offset)
	}
	query := func(q string) [][]string {
		t.Helper()
		r, e := pool.Query(q)
		if e != nil {
			t.Fatal(e)
		}
		defer r.Close()
		return benchRows(t, r)
	}
	t.Log("SERVER", query("SELECT VERSION(),@@innodb_buffer_pool_size"), "SAMPLE", query("SELECT status,count(*) FROM tickets GROUP BY status"))
	type scenario struct {
		name string
		sql  []string
	}
	var cases []scenario
	add := func(name, q string) { cases = append(cases, scenario{name, []string{q}}) }
	order := " ORDER BY created_at DESC, id DESC"
	for _, c := range []struct{ name, where string }{
		{"requester", " WHERE requester_id=2"}, {"agent", " WHERE assignee_id=101"}, {"agent-state", " WHERE assignee_id=101 AND status='in_progress'"},
		{"admin", ""}, {"admin-state", " WHERE status='closed'"}, {"admin-category", " WHERE category='billing'"}, {"admin-state-category", " WHERE status='closed' AND category='billing'"},
		{"queue", " WHERE status='open' AND assignee_id IS NULL"},
	} {
		columns := summaryColumns
		if c.name == "queue" {
			columns = "id,title,category,priority,created_at"
		}
		add(c.name+"-count", "SELECT COUNT(*) FROM tickets"+c.where)
		add(c.name+"-page", "SELECT "+columns+" FROM tickets"+c.where+order+" LIMIT 20")
	}
	add("admin-deep", fmt.Sprintf("SELECT %s FROM tickets%s LIMIT 20 OFFSET %d", summaryColumns, order, n*9/10))
	for _, scope := range []struct{ name, filter string }{{"all", ""}, {"billing", "category='billing'"}, {"agent", "assignee_id=101"}, {"unassigned", "assignee_id IS NULL"}} {
		where := ""
		if scope.filter != "" {
			where = " WHERE " + scope.filter
		}
		add("stats-"+scope.name, "SELECT status,COUNT(*) AS n FROM tickets"+where+" GROUP BY status")
	}
	old := scenario{name: "old-four-cards"}
	for _, s := range []string{"open", "in_progress", "resolved", "closed"} {
		where := " FROM tickets WHERE status='" + s + "'"
		old.sql = append(old.sql, "SELECT COUNT(*)"+where, "SELECT "+summaryColumns+where+order+" LIMIT 1")
	}
	cases = append(cases, old)
	before := make(map[string][][]string)
	for _, phase := range []string{"baseline", "candidate"} {
		if phase == "candidate" {
			if err := runner.Migrate(b2Candidate); err != nil {
				t.Fatal(err)
			}
			assertVersion(t, runner, b2Candidate)
		}
		query("ANALYZE TABLE tickets")
		t.Log("INDEX", phase, query("SHOW INDEX FROM tickets"))
		for _, c := range cases {
			for _, q := range c.sql {
				got := query(q)
				if strings.Contains(q, "GROUP BY") {
					slices.SortFunc(got, func(a, b []string) int { return strings.Compare(a[0], b[0]) })
				}
				if phase == "baseline" {
					before[q] = got
				} else if !reflect.DeepEqual(before[q], got) {
					t.Fatalf("migration changed %s results", c.name)
				}
				if n == 100000 {
					t.Logf("PLAN %s %s\n%s\n%v\n%s", phase, c.name, q, query("EXPLAIN "+q), query("EXPLAIN ANALYZE "+q))
				}
			}
			var samples []time.Duration
			for i := 0; i < 23; i++ {
				start := time.Now()
				for _, q := range c.sql {
					query(q)
				}
				elapsed := time.Since(start)
				if i >= 3 {
					samples = append(samples, elapsed)
				}
			}
			slices.Sort(samples)
			t.Logf("TIME %d %s %s %.3f %.3f", n, phase, c.name, float64(samples[9]+samples[10])/2e6, float64(samples[18])/1e6)
		}
	}
}

func benchRows(t *testing.T, rows *sql.Rows) [][]string {
	t.Helper()
	columns, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	result := [][]string{}
	for rows.Next() {
		values := make([]sql.NullString, len(columns))
		dest := make([]any, len(columns))
		for i := range values {
			dest[i] = &values[i]
		}
		if err := rows.Scan(dest...); err != nil {
			t.Fatal(err)
		}
		line := make([]string, len(columns))
		for i, v := range values {
			line[i] = "NULL"
			if v.Valid {
				line[i] = strings.TrimSpace(v.String)
			}
		}
		result = append(result, line)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return result
}
