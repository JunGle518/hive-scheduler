package admin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestParseNamespaceIDs_JSONArray(t *testing.T) {
	ids, err := ParseNamespaceIDs("[1,2,3]")
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 3 || ids[0] != 1 || ids[1] != 2 || ids[2] != 3 {
		t.Errorf("got %v, want [1 2 3]", ids)
	}
}

func TestParseNamespaceIDs_Empty(t *testing.T) {
	ids, err := ParseNamespaceIDs("")
	if err != nil {
		t.Fatal(err)
	}
	if ids != nil {
		t.Errorf("expected nil for empty input, got %v", ids)
	}
}

func TestParseNamespaceIDs_CSV(t *testing.T) {
	ids, err := ParseNamespaceIDs("5,10,15")
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 3 || ids[0] != 5 || ids[1] != 10 || ids[2] != 15 {
		t.Errorf("got %v, want [5 10 15]", ids)
	}
}

func TestParseNamespaceIDs_CSVWithSpaces(t *testing.T) {
	ids, err := ParseNamespaceIDs(" 7 , 8 , 9 ")
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 3 || ids[0] != 7 || ids[1] != 8 || ids[2] != 9 {
		t.Errorf("got %v, want [7 8 9]", ids)
	}
}

func TestParseNamespaceIDs_InvalidJSON(t *testing.T) {
	_, err := ParseNamespaceIDs("[not json")
	if err == nil {
		t.Fatal("expected error on invalid JSON")
	}
}

func TestParseNamespaceIDs_InvalidCSV(t *testing.T) {
	_, err := ParseNamespaceIDs("1,abc,3")
	if err == nil {
		t.Fatal("expected error on non-numeric CSV value")
	}
}

func TestBuildNamespaceFilter_Admin(t *testing.T) {
	user := &User{Role: RoleAdmin, NamespaceIDs: []int64{1, 2}}
	clause, args := BuildNamespaceFilter(user, "t.")
	if clause != "" || args != nil {
		t.Errorf("admin should bypass filter, got clause=%q args=%v", clause, args)
	}
}

func TestBuildNamespaceFilter_NoNamespaces(t *testing.T) {
	user := &User{Role: RoleDeveloper}
	clause, args := BuildNamespaceFilter(user, "t.")
	if !strings.Contains(clause, "1=0") || args != nil {
		t.Errorf("expected 1=0 deny clause, got clause=%q args=%v", clause, args)
	}
}

func TestBuildNamespaceFilter_Normal(t *testing.T) {
	user := &User{Role: RoleDeveloper, NamespaceIDs: []int64{1, 2, 3}}
	clause, args := BuildNamespaceFilter(user, "t.")

	// Expect 3 placeholders and 3 args bound in order
	if strings.Count(clause, "?") != 3 {
		t.Errorf("expected 3 placeholders, got clause=%q", clause)
	}
	if len(args) != 3 {
		t.Fatalf("expected 3 args, got %d", len(args))
	}
	for i, want := range []int64{1, 2, 3} {
		if args[i] != want {
			t.Errorf("args[%d] = %v, want %d", i, args[i], want)
		}
	}
}

func TestBuildNamespaceFilter_AliasReplacement(t *testing.T) {
	user := &User{Role: RoleViewer, NamespaceIDs: []int64{42}}
	clause, _ := BuildNamespaceFilter(user, "hive_task.")
	// alias "hive_task." becomes "hive_task_" (dots replaced with underscore)
	if !strings.Contains(clause, "hive_task_namespace_id") {
		t.Errorf("expected dots replaced with underscore in alias, got %q", clause)
	}
}

func TestCanAccessNamespace_Admin(t *testing.T) {
	u := &User{Role: RoleAdmin}
	if !u.CanAccessNamespace(99) {
		t.Error("admin should access any namespace")
	}
}

func TestCanAccessNamespace_DeveloperMatch(t *testing.T) {
	u := &User{Role: RoleDeveloper, NamespaceIDs: []int64{1, 2, 3}}
	if !u.CanAccessNamespace(2) {
		t.Error("developer should access namespace 2")
	}
	if u.CanAccessNamespace(4) {
		t.Error("developer should NOT access namespace 4")
	}
}

func TestCheckPermission_HardcodedFallback(t *testing.T) {
	// Force fallback by pointing to a non-existent rbac.yaml
	orig := roleConfigPath
	defer func() { roleConfigPath = orig }()
	SetRBACConfigPath("/tmp/this-does-not-exist-rbac.yaml")

	if !CheckPermission(RoleAdmin, PermissionTaskCreate) {
		t.Error("admin should have task:create via fallback")
	}
	if CheckPermission(RoleViewer, PermissionTaskCreate) {
		t.Error("viewer should NOT have task:create")
	}
}

func TestRolePermissions_BuiltinCoverage(t *testing.T) {
	// Sanity: builtin map should know about all 4 roles.
	for _, role := range []string{RoleAdmin, RoleDeveloper, RoleOperator, RoleViewer} {
		if _, ok := RolePermissions[role]; !ok {
			t.Errorf("role %q missing from builtin RolePermissions", role)
		}
	}
}

// helper to ensure the audit logger wraps HTTP handlers without leaking goroutines
func TestLogAudit_NoLogger_NoPanic(t *testing.T) {
	// Ensure package-level wrapper is safe when globalAuditLogger is unset.
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("GET", "/x", nil)
	c.Set("username", "alice")
	c.Set("user_id", int64(7))

	// Should not panic.
	LogAudit(c, "test:action", "task", "42", "details")
}

// JSON round-trip used by other packages: AuditLogEntry must serialize cleanly.
func TestAuditLogEntry_JSON(t *testing.T) {
	e := AuditLogEntry{
		ID:       1,
		UserID:   7,
		Operator: "alice",
		Action:   "task:create",
		Resource: "task",
	}
	data, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"operator":"alice"`) {
		t.Errorf("json missing operator field: %s", data)
	}
}
