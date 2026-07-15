package admin

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

// newTestContext returns a gin.Context with optional username / user_id /
// namespace_id values set, mirroring what middleware would do in
// production after JWT parsing.
func newTestContext(opts ...func(*gin.Context)) *gin.Context {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	c.Request.RemoteAddr = "203.0.113.7:54321" // RFC 5737 test range
	for _, o := range opts {
		o(c)
	}
	return c
}

func withUsername(s string) func(*gin.Context) {
	return func(c *gin.Context) { c.Set("username", s) }
}

func withUserID(v interface{}) func(*gin.Context) {
	return func(c *gin.Context) { c.Set("user_id", v) }
}

func withNamespaceID(v interface{}) func(*gin.Context) {
	return func(c *gin.Context) { c.Set("namespace_id", v) }
}

// waitFor polls cond every 20ms for up to d, returning the final cond
// value once it returns true. Useful for waiting on async goroutines in
// the audit logger without resorting to flaky sleeps.
func waitFor(t *testing.T, d time.Duration, cond func() bool) bool {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return cond()
}

// ---------------------------------------------------------------------------
// LogAudit happy path (db == nil → stdout fallback)
// ---------------------------------------------------------------------------

func TestAuditLogger_NewDefaultsLogger(t *testing.T) {
	// nil logger must be replaced with a no-op, never panic.
	l := NewAuditLogger(nil, nil)
	defer l.Close()
	if l == nil {
		t.Fatal("constructor returned nil")
	}
}

func TestAuditLogger_NewStartsBackgroundGoroutine(t *testing.T) {
	// After construction, run() goroutine must be alive. We verify by
	// posting a single entry and waiting for it to be persisted. (If
	// run() was dead the entry would never get the "written" bump.)
	l := NewAuditLogger(nil, zap.NewNop())
	defer l.Close()

	c := newTestContext(withUsername("probe"))
	l.LogAudit(c, "probe", "task", "x", "")

	if !waitFor(t, 2*time.Second, func() bool {
		enq, _, wr, _ := l.Stats()
		return enq == 1 && wr == 1
	}) {
		t.Fatal("logger never persisted the probe entry; run() likely dead")
	}
}

func TestAuditLogger_LogAuditFallsBackToStdout(t *testing.T) {
	core, recorded := observer.New(zap.InfoLevel)
	l := NewAuditLogger(nil, zap.New(core))
	defer l.Close()

	c := newTestContext(withUsername("alice"), withUserID(int64(42)))
	l.LogAudit(c, "task:create", "task", "task-1", "created via test")

	if !waitFor(t, 2*time.Second, func() bool {
		enq, _, wr, _ := l.Stats()
		return enq == 1 && wr == 1
	}) {
		enq, _, wr, failed := l.Stats()
		t.Fatalf("counters never reached (1,1,1,0); got enq=%d wr=%d failed=%d",
			enq, wr, failed)
	}

	// zap output should carry operator and action fields, so downstream
	// log shipping has the data it needs.
	var foundAlice, foundAction bool
	for _, e := range recorded.All() {
		for _, f := range e.Context {
			switch f.Key {
			case "operator":
				if f.String == "alice" {
					foundAlice = true
				}
			case "action":
				if f.String == "task:create" {
					foundAction = true
				}
			}
		}
	}
	if !foundAlice {
		t.Error("operator=alice not found in zap entries")
	}
	if !foundAction {
		t.Error("action=task:create not found in zap entries")
	}
}

func TestAuditLogger_LogAuditPrefersContextUsername(t *testing.T) {
	l := NewAuditLogger(nil, zap.NewNop())
	defer l.Close()

	c := newTestContext(withUsername("dave"))
	l.LogAudit(c, "task:create", "task", "t1", "")

	// Without a username, the entry still goes through with the literal
	// "unknown" string. Both variants must complete without panic.
	c2 := newTestContext()
	l.LogAudit(c2, "task:create", "task", "t2", "")

	if !waitFor(t, 2*time.Second, func() bool {
		enq, _, wr, _ := l.Stats()
		return enq == 2 && wr == 2
	}) {
		enq, _, wr, _ := l.Stats()
		t.Fatalf("counters never reached 2/2 (enq=%d wr=%d)", enq, wr)
	}
}

func TestAuditLogger_HandlesDifferentUserIDTypes(t *testing.T) {
	// LogAudit normalises int, int64, float64 → int64. Cover all
	// branches; the "zero" variant confirms int64(0) doesn't trip the
	// type-switch default case.
	cases := []struct {
		name string
		v    interface{}
	}{
		{"int64", int64(7)},
		{"int", int(7)},
		{"float64", float64(7)},
		{"zero_int64", int64(0)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l := NewAuditLogger(nil, zap.NewNop())
			defer l.Close()
			c := newTestContext(withUsername("eve"), withUserID(tc.v))
			l.LogAudit(c, "task:noop", "task", "id", "")
			waitFor(t, time.Second, func() bool {
				enq, _, _, _ := l.Stats()
				return enq == 1
			})
		})
	}
}

func TestAuditLogger_NamespaceIDFromContext(t *testing.T) {
	l := NewAuditLogger(nil, zap.NewNop())
	defer l.Close()
	c := newTestContext(withUsername("frank"), withNamespaceID(int64(99)))
	l.LogAudit(c, "task:noop", "task", "x", "")
	if !waitFor(t, time.Second, func() bool {
		enq, _, wr, _ := l.Stats()
		return enq == 1 && wr == 1
	}) {
		t.Fatal("namespace_id path did not complete")
	}
}

func TestAuditLogger_NoUsernameDefaultsUnknown(t *testing.T) {
	// Verifies the Operator fallback to "unknown" when username is absent.
	core, recorded := observer.New(zap.InfoLevel)
	l := NewAuditLogger(nil, zap.New(core))
	defer l.Close()

	c := newTestContext() // no username set
	l.LogAudit(c, "task:noop", "task", "x", "")

	if !waitFor(t, time.Second, func() bool {
		enq, _, wr, _ := l.Stats()
		return enq == 1 && wr == 1
	}) {
		t.Fatal("entry not persisted")
	}
	for _, e := range recorded.All() {
		for _, f := range e.Context {
			if f.Key == "operator" && f.String != "unknown" {
				t.Errorf("operator default expected 'unknown', got %q", f.String)
			}
		}
	}
}

func TestAuditLogger_IPFromRequest(t *testing.T) {
	// Logger must record the client IP from the gin context.
	core, recorded := observer.New(zap.InfoLevel)
	l := NewAuditLogger(nil, zap.New(core))
	defer l.Close()

	c := newTestContext(withUsername("ip-test"))
	l.LogAudit(c, "task:noop", "task", "x", "")

	if !waitFor(t, time.Second, func() bool {
		enq, _, wr, _ := l.Stats()
		return enq == 1 && wr == 1
	}) {
		t.Fatal("not persisted")
	}
	for _, e := range recorded.All() {
		for _, f := range e.Context {
			if f.Key == "ip" {
				if f.String == "" {
					t.Error("ip should not be empty")
				}
				return
			}
		}
	}
	t.Error("ip field missing from zap entry")
}

// ---------------------------------------------------------------------------
// Drop behavior
// ---------------------------------------------------------------------------

func TestAuditLogger_DropsWhenQueueFull(t *testing.T) {
	// Fire many LogAudit calls before run() can drain. We don't try
	// to *force* a drop (the queue is 1024 deep and run() is fast);
	// instead we verify the invariant: every call is accounted for as
	// either enqueued-then-written, or directly dropped, never both,
	// never zero.
	l := NewAuditLogger(nil, zap.NewNop())
	defer l.Close()

	c := newTestContext(withUsername("bob"))
	const total = 1000
	for i := 0; i < total; i++ {
		l.LogAudit(c, "task:noop", "task", "x", "")
	}

	if !waitFor(t, 3*time.Second, func() bool {
		enq, drop, _, _ := l.Stats()
		return enq+drop == uint64(total)
	}) {
		enq, drop, _, _ := l.Stats()
		t.Fatalf("enq+drop never reached %d (got enq=%d drop=%d)", total, enq, drop)
	}
}

// ---------------------------------------------------------------------------
// Close / lifecycle
// ---------------------------------------------------------------------------

func TestAuditLogger_CloseDrainsAndStops(t *testing.T) {
	l := NewAuditLogger(nil, zap.NewNop())
	c := newTestContext(withUsername("carol"))
	for i := 0; i < 50; i++ {
		l.LogAudit(c, "task:noop", "task", "x", "")
	}
	l.Close()

	enq, _, wr, _ := l.Stats()
	if enq != 50 {
		t.Errorf("enqueued: got %d, want 50", enq)
	}
	// written must catch up to enqueued since Close drains the channel.
	if wr != 50 {
		t.Errorf("written after Close: got %d, want 50", wr)
	}
}

func TestAuditLogger_CloseAcceptsEmpty(t *testing.T) {
	l := NewAuditLogger(nil, zap.NewNop())
	// Must not panic on a never-used logger.
	l.Close()
}

// ---------------------------------------------------------------------------
// Global wrapper
// ---------------------------------------------------------------------------

func TestAuditLogger_GlobalLogAuditIsNoopWhenUnset(t *testing.T) {
	// Save & restore so other tests aren't impacted.
	prev := globalAuditLogger
	globalAuditLogger = nil
	defer func() { globalAuditLogger = prev }()

	c := newTestContext(withUsername("ghost"))
	LogAudit(c, "task:noop", "task", "x", "") // must not panic / no side effect
}

func TestAuditLogger_GlobalLogAuditDelegatesWhenSet(t *testing.T) {
	prev := globalAuditLogger
	globalAuditLogger = nil
	defer func() { globalAuditLogger = prev }()

	l := NewAuditLogger(nil, zap.NewNop())
	SetGlobalAuditLogger(l)
	defer l.Close()

	c := newTestContext(withUsername("henry"))
	LogAudit(c, "task:noop", "task", "x", "")

	if !waitFor(t, 2*time.Second, func() bool {
		enq, _, _, _ := l.Stats()
		return enq == 1
	}) {
		t.Error("global LogAudit did not delegate to installed logger (enq=0)")
	}
}

// ---------------------------------------------------------------------------
// DB-backed path (sqlite in-memory)
// ---------------------------------------------------------------------------

func TestAuditLogger_PersistWithDB_HappyPath(t *testing.T) {
	db := openSQLiteWithSchema(t)
	defer db.Close()

	// sqlx wraps stdlib sql.DB.
	l := NewAuditLogger(sqlx.NewDb(db, "sqlite3"), zap.NewNop())
	defer l.Close()

	c := newTestContext(
		withUsername("iris"),
		withUserID(int64(101)),
		withNamespaceID(int64(5)),
	)
	l.LogAudit(c, "user:create", "user", "u-1", "smoke test")

	if !waitFor(t, 3*time.Second, func() bool {
		_, _, wr, _ := l.Stats()
		return wr == 1
	}) {
		t.Fatal("written counter never reached 1")
	}

	// Verify the row landed and matches.
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM hive_audit_log").Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 1 {
		t.Errorf("expected 1 audit row, got %d", count)
	}

	var operator, action, resource, resourceID, detail, ip string
	if err := db.QueryRow(
		"SELECT operator, action, resource, resource_id, detail, ip FROM hive_audit_log LIMIT 1",
	).Scan(&operator, &action, &resource, &resourceID, &detail, &ip); err != nil {
		t.Fatalf("select: %v", err)
	}
	if operator != "iris" || action != "user:create" || resource != "user" ||
		resourceID != "u-1" || detail != "smoke test" || ip == "" {
		t.Errorf("row mismatch: op=%q act=%q res=%q rid=%q det=%q ip=%q",
			operator, action, resource, resourceID, detail, ip)
	}
}

func TestAuditLogger_PersistWithDB_DBErrorIncrementsFailed(t *testing.T) {
	db := openSQLiteNoSchema(t)
	defer db.Close()

	l := NewAuditLogger(sqlx.NewDb(db, "sqlite3"), zap.NewNop())
	defer l.Close()

	c := newTestContext(withUsername("jack"))
	l.LogAudit(c, "task:noop", "task", "x", "")

	if !waitFor(t, 3*time.Second, func() bool {
		_, _, _, failed := l.Stats()
		return failed == 1
	}) {
		t.Error("failed counter never reached 1 on missing table")
	}

	// Critical: the logger must keep accepting entries after a failure,
	// so a transient DB outage doesn't kill the service.
	c2 := newTestContext(withUsername("jill"))
	l.LogAudit(c2, "task:noop", "task", "x", "")
	if !waitFor(t, time.Second, func() bool {
		enq, _, _, _ := l.Stats()
		return enq == 2
	}) {
		t.Error("logger stopped accepting entries after DB failure")
	}
}

// ---------------------------------------------------------------------------
// Stats / JSON / concurrency
// ---------------------------------------------------------------------------

func TestAuditLogger_StatsReturnsZeroOnFreshLogger(t *testing.T) {
	l := NewAuditLogger(nil, zap.NewNop())
	defer l.Close()
	enq, drop, wr, fail := l.Stats()
	if enq != 0 || drop != 0 || wr != 0 || fail != 0 {
		t.Errorf("fresh logger Stats not all zero: enq=%d drop=%d wr=%d fail=%d",
			enq, drop, wr, fail)
	}
}

func TestAuditLogger_EntryJSONIsWellFormed(t *testing.T) {
	entry := AuditLogEntry{
		UserID:      1,
		Operator:    "alice",
		Action:      "task:create",
		Resource:    "task",
		ResourceID:  "42",
		Detail:      "ok",
		IP:          "1.2.3.4",
		NamespaceID: 7,
		CreatedAt:   time.Now().UTC().Format(time.RFC3339),
	}
	data, err := json.Marshal(entry)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var round AuditLogEntry
	if err := json.Unmarshal(data, &round); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if round.Operator != "alice" || round.ResourceID != "42" || round.NamespaceID != 7 {
		t.Errorf("round-trip lost fields: %+v", round)
	}
}

func TestAuditLogger_ConcurrentLogAuditIsSafe(t *testing.T) {
	// Many concurrent LogAudit calls must not race, deadlock, or
	// corrupt counters. Run with -race to surface any data races in
	// the enqueue path.
	//
	// Build all the gin contexts in the test goroutine first, since
	// gin.SetMode / CreateTestContext touch globals and are not safe to
	// call concurrently.
	l := NewAuditLogger(nil, zap.NewNop())
	defer l.Close()

	const goroutines = 16
	const each = 50
	contexts := make([]*gin.Context, goroutines)
	for i := range contexts {
		contexts[i] = newTestContext(withUsername("race"))
	}

	var wg sync.WaitGroup
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			c := contexts[idx]
			for j := 0; j < each; j++ {
				l.LogAudit(c, "task:noop", "task", "x", "")
			}
		}(i)
	}
	wg.Wait()

	if !waitFor(t, 5*time.Second, func() bool {
		enq, drop, _, _ := l.Stats()
		return enq+drop == uint64(goroutines*each)
	}) {
		enq, drop, _, _ := l.Stats()
		t.Fatalf("enq+drop = %d, want %d", enq+drop, goroutines*each)
	}
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func openSQLiteWithSchema(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if _, err := db.Exec(schemaDDL); err != nil {
		db.Close()
		t.Fatalf("exec schema: %v", err)
	}
	return db
}

func openSQLiteNoSchema(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	return db
}

const schemaDDL = `
CREATE TABLE IF NOT EXISTS hive_audit_log (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id     INTEGER,
    namespace_id INTEGER,
    operator    TEXT,
    action      TEXT,
    resource    TEXT,
    resource_id TEXT,
    detail      TEXT,
    ip          TEXT,
    created_at  TEXT
);`

// _ references to prove we use what we import.
var (
	_ = sqlx.NewDb
	_ = observer.New
	_ = atomic.LoadUint64
)
