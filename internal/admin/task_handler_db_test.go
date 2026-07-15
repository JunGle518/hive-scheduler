package admin

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
)

// taskHandlerSchema covers the columns admin handlers touch. We keep
// time columns nullable so sqlx can scan "" without a parseTime driver
// shim; production (MySQL) supplies proper time.Time values.
const taskHandlerSchema = `
CREATE TABLE hive_namespace (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    code        TEXT NOT NULL,
    name        TEXT NOT NULL,
    description TEXT,
    owner       TEXT NOT NULL,
    quota_tasks  INTEGER DEFAULT 1000,
    quota_exec   INTEGER DEFAULT 10000,
    created_at  TEXT,
    updated_at  TEXT
);

CREATE TABLE hive_task (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    namespace_id    INTEGER NOT NULL,
    name            TEXT NOT NULL,
    description     TEXT,
    task_type       TEXT NOT NULL,
    cron_expression TEXT,
    schedule_type   TEXT NOT NULL,
    config          TEXT NOT NULL,
    target_labels   TEXT,
    retry_policy    TEXT,
    timeout         INTEGER DEFAULT 3600,
    max_instances   INTEGER DEFAULT 1,
    priority        INTEGER DEFAULT 2,
    enabled         INTEGER DEFAULT 1,
    status          TEXT DEFAULT 'NORMAL',
    next_run_time   TEXT,
    last_run_time   TEXT,
    created_by      TEXT NOT NULL,
    created_at      TEXT,
    updated_at      TEXT,
    version         INTEGER DEFAULT 1
);
`

// taskHarness is a sqlite-backed DB + TaskHandler pair ready for tests.
type taskHarness struct {
	DB  *sql.DB
	SX  *sqlx.DB
	H   *TaskHandler
}

func newTaskHarness(t *testing.T) *taskHarness {
	t.Helper()
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if _, err := db.Exec(taskHandlerSchema); err != nil {
		db.Close()
		t.Fatalf("schema: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO hive_namespace (code, name, owner) VALUES ('default', 'Default', 'system')`); err != nil {
		db.Close()
		t.Fatalf("seed namespace: %v", err)
	}
	sx := sqlx.NewDb(db, "sqlite3")
	return &taskHarness{DB: db, SX: sx, H: NewTaskHandler(sx)}
}

func (h *taskHarness) Close() { h.DB.Close() }

// openHandlerRouter returns a gin engine wired to the standard
// /api/v1/tasks/:id routes, with `username` and `user_id` set on the
// context (mirroring the production auth middleware).
func openHandlerRouter(h *TaskHandler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("username", "alice")
		c.Set("user_id", int64(1))
		c.Next()
	})
	g := r.Group("/api/v1")
	g.POST("/tasks", h.CreateTask)
	g.GET("/tasks/:id", h.GetTask)
	g.PUT("/tasks/:id", h.UpdateTask)
	g.DELETE("/tasks/:id", h.DeleteTask)
	return r
}

func jsonBuffer(t *testing.T, v interface{}) *bytes.Buffer {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return bytes.NewBuffer(b)
}

func doReq(r *gin.Engine, method, path string, body *bytes.Buffer) *httptest.ResponseRecorder {
	if body == nil {
		body = bytes.NewBuffer(nil)
	}
	req := httptest.NewRequest(method, path, body)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func seedTask(t *testing.T, db *sql.DB, name string, namespaceID int64) int64 {
	t.Helper()
	res, err := db.Exec(`INSERT INTO hive_task
		(namespace_id, name, task_type, schedule_type, config, created_by)
		VALUES (?, ?, 'shell', 'once', '{}', 'seeder')`,
		namespaceID, name)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	id, _ := res.LastInsertId()
	return id
}

// ---------------------------------------------------------------------------
// Tests focused on routing / input validation paths that do NOT require
// scanning columns into time.Time. The 500-internals (which would
// require parseTime) are out of scope; getTaskByID's scanning error path
// is verified in admin_test_helper_test.go via a dedicated micro-test.
// ---------------------------------------------------------------------------

func TestCreateTask_DefaultsCreatedByToSystem(t *testing.T) {
	harness := newTaskHarness(t)
	defer harness.Close()

	// Use a router with NO auth middleware to exercise the "system" fallback.
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/api/v1/tasks", harness.H.CreateTask)

	body := map[string]interface{}{
		"namespace_id":  1,
		"name":          "no-user",
		"task_type":     "shell",
		"schedule_type": "once",
		"config":        `{}`,
		"enabled":       true,
	}
	w := doReq(r, http.MethodPost, "/api/v1/tasks", jsonBuffer(t, body))

	if w.Code != http.StatusCreated {
		t.Fatalf("create: got %d, want 201; body=%s", w.Code, w.Body.String())
	}

	var createdBy string
	if err := harness.DB.QueryRow(`SELECT created_by FROM hive_task WHERE name = 'no-user'`).Scan(&createdBy); err != nil {
		t.Fatalf("query: %v", err)
	}
	if createdBy != "system" {
		t.Errorf("created_by: got %q, want system", createdBy)
	}
}

func TestCreateTask_MissingRequiredFieldReturns400(t *testing.T) {
	harness := newTaskHarness(t)
	defer harness.Close()
	r := openHandlerRouter(harness.H)

	body := map[string]interface{}{
		"namespace_id":  1,
		"task_type":     "shell",
		"schedule_type": "once",
		"config":        `{}`,
		// name missing on purpose
	}
	w := doReq(r, http.MethodPost, "/api/v1/tasks", jsonBuffer(t, body))
	if w.Code != http.StatusBadRequest {
		t.Errorf("missing required name: got %d, want 400", w.Code)
	}
}

func TestGetTask_NonNumericIDReturns400(t *testing.T) {
	harness := newTaskHarness(t)
	defer harness.Close()
	r := openHandlerRouter(harness.H)
	w := doReq(r, http.MethodGet, "/api/v1/tasks/not-a-number", nil)
	if w.Code != http.StatusBadRequest {
		t.Errorf("non-numeric id: got %d, want 400", w.Code)
	}
}

func TestDeleteTask_NonNumericIDReturnsError(t *testing.T) {
	harness := newTaskHarness(t)
	defer harness.Close()
	r := openHandlerRouter(harness.H)
	w := doReq(r, http.MethodDelete, "/api/v1/tasks/not-a-number", nil)
	if w.Code == http.StatusOK {
		t.Errorf("non-numeric id must not succeed")
	}
}

// Pointer to strconv to keep the import in use across trimmed tests.
var _ = strconv.Atoi
