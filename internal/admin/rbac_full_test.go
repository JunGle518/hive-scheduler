package admin

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestCheckPermission_AdminHasAll(t *testing.T) {
	perms := []string{
		PermissionTaskCreate, PermissionTaskDelete,
		PermissionUserDelete, PermissionAuditView,
		PermissionMetricsView,
	}
	for _, p := range perms {
		if !CheckPermission(RoleAdmin, p) {
			t.Errorf("admin should have %s", p)
		}
	}
}

func TestCheckPermission_ViewerIsReadOnly(t *testing.T) {
	denied := []string{
		PermissionTaskCreate, PermissionTaskUpdate, PermissionTaskDelete, PermissionTaskExecute,
		PermissionDAGCreate, PermissionDAGDelete, PermissionUserDelete, PermissionAlertManage,
	}
	for _, p := range denied {
		if CheckPermission(RoleViewer, p) {
			t.Errorf("viewer should NOT have %s", p)
		}
	}
	allowed := []string{
		PermissionNamespaceView, PermissionTaskView,
		PermissionDAGView, PermissionExecutorView, PermissionMetricsView,
	}
	for _, p := range allowed {
		if !CheckPermission(RoleViewer, p) {
			t.Errorf("viewer should have %s", p)
		}
	}
}

func TestCheckPermission_UnknownRoleIsDenied(t *testing.T) {
	if CheckPermission("ghost", PermissionTaskView) {
		t.Error("unknown role should not be granted any permission")
	}
	if CheckPermission("", PermissionTaskView) {
		t.Error("empty role should not be granted any permission")
	}
}

func TestCheckAnyPermission(t *testing.T) {
	if !CheckAnyPermission(RoleOperator, PermissionTaskCreate, PermissionTaskExecute) {
		t.Error("operator has task:execute, should satisfy ANY check")
	}
	if CheckAnyPermission(RoleViewer, PermissionTaskCreate, PermissionTaskDelete) {
		t.Error("viewer has neither; ANY check should fail")
	}
}

func TestCheckAllPermissions(t *testing.T) {
	if !CheckAllPermissions(RoleAdmin, PermissionTaskCreate, PermissionTaskDelete, PermissionAuditView) {
		t.Error("admin should have all three")
	}
	if CheckAllPermissions(RoleDeveloper, PermissionTaskCreate, PermissionUserDelete) {
		t.Error("developer lacks user:delete; ALL check should fail")
	}
}

func TestHasPermissionInGroup(t *testing.T) {
	if !HasPermissionInGroup(RoleOperator, "task") {
		t.Error("operator has task:execute in task group")
	}
	if HasPermissionInGroup(RoleViewer, "user") {
		t.Error("viewer has nothing in user group")
	}
	if HasPermissionInGroup(RoleAdmin, "no-such-group") {
		t.Error("unknown group should return false")
	}
}

func TestGetRolePermissions_ReturnsCopy(t *testing.T) {
	a := GetRolePermissions(RoleAdmin)
	b := GetRolePermissions(RoleAdmin)
	if len(a) == 0 {
		t.Fatal("admin should have permissions")
	}
	if len(a) != len(b) {
		t.Fatal("two calls returned different lengths")
	}
	// mutate a; b must not change (proves it's a defensive copy)
	a[0] = "tampered"
	if b[0] == "tampered" {
		t.Error("GetRolePermissions returned shared slice")
	}
}

func TestGetRolePermissions_UnknownRole(t *testing.T) {
	if got := GetRolePermissions("nope"); len(got) != 0 {
		t.Errorf("unknown role: got %d permissions, want 0", len(got))
	}
}

func TestContainsPermission(t *testing.T) {
	perms := []Permission{PermissionTaskCreate, PermissionTaskView}
	if !ContainsPermission(perms, PermissionTaskView) {
		t.Error("expected contains PermissionTaskView")
	}
	if ContainsPermission(perms, PermissionTaskDelete) {
		t.Error("did not expect contains PermissionTaskDelete")
	}
	if ContainsPermission(nil, PermissionTaskView) {
		t.Error("nil slice should not contain anything")
	}
}

func TestIsRoleHigherOrEqual(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{RoleAdmin, RoleAdmin, true},
		{RoleAdmin, RoleViewer, true},
		{RoleViewer, RoleAdmin, false},
		{RoleDeveloper, RoleOperator, true},
		{RoleOperator, RoleDeveloper, false},
		{"unknown", RoleViewer, false},
		{RoleViewer, "unknown", false},
	}
	for _, tc := range cases {
		if got := IsRoleHigherOrEqual(tc.a, tc.b); got != tc.want {
			t.Errorf("IsRoleHigherOrEqual(%q,%q)=%v want %v", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestValidateRole(t *testing.T) {
	for _, r := range []string{RoleAdmin, RoleDeveloper, RoleOperator, RoleViewer} {
		if !ValidateRole(r) {
			t.Errorf("%q should be valid", r)
		}
	}
	if ValidateRole("superuser") {
		t.Error("superuser should not be valid")
	}
}

func TestGetRolesAbove(t *testing.T) {
	above := GetRolesAbove(RoleViewer)
	if len(above) == 0 {
		t.Error("viewer should have roles above it")
	}
	for _, r := range above {
		if !IsRoleHigherOrEqual(r, RoleViewer) {
			t.Errorf("%q should be >= viewer", r)
		}
	}
}

func TestFilterByPermission_Generic(t *testing.T) {
	type resource struct {
		Owner string
		Name  string
	}
	resources := []resource{
		{Owner: "alice", Name: "r1"},
		{Owner: "bob", Name: "r2"},
		{Owner: "alice", Name: "r3"},
	}
	// admin can see everything
	got := FilterByPermission(RoleAdmin, resources, func(r resource) bool { return true })
	if len(got) != 3 {
		t.Errorf("admin: got %d, want 3", len(got))
	}
	// non-admin: canView filters by owner == "alice"
	canView := func(r resource) bool { return r.Owner == "alice" }
	got = FilterByPermission(RoleOperator, resources, canView)
	if len(got) != 2 {
		t.Errorf("operator: got %d, want 2", len(got))
	}
}

// ---------------------------------------------------------------------------
// Middleware tests
// ---------------------------------------------------------------------------

func runMiddleware(t *testing.T, mw gin.HandlerFunc, role string) int {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/x", func(c *gin.Context) {
		if role != "" {
			u := &User{Username: "tester", Role: role}
			c.Set("user", u)
		}
		c.Next()
	}, mw, func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w.Code
}

func TestRBACMiddleware_AdminBypassesCheck(t *testing.T) {
	code := runMiddleware(t, RBACMiddleware(PermissionUserDelete), RoleAdmin)
	if code != http.StatusOK {
		t.Errorf("admin should bypass RBAC, got %d", code)
	}
}

func TestRBACMiddleware_DeniesMissingUser(t *testing.T) {
	code := runMiddleware(t, RBACMiddleware(PermissionTaskView), "")
	if code != http.StatusUnauthorized {
		t.Errorf("missing user should be 401, got %d", code)
	}
}

func TestRBACMiddleware_DeniesInsufficientPermission(t *testing.T) {
	code := runMiddleware(t, RBACMiddleware(PermissionUserDelete), RoleViewer)
	if code != http.StatusForbidden {
		t.Errorf("viewer denied user:delete should be 403, got %d", code)
	}
}

func TestRBACMiddleware_AllowsSufficientPermission(t *testing.T) {
	code := runMiddleware(t, RBACMiddleware(PermissionTaskView), RoleViewer)
	if code != http.StatusOK {
		t.Errorf("viewer allowed task:view should be 200, got %d", code)
	}
}

func TestRBACMiddlewareAny(t *testing.T) {
	// viewer has task:view, denied for task:create. ANY should pass.
	code := runMiddleware(t, RBACMiddlewareAny(PermissionTaskCreate, PermissionTaskView), RoleViewer)
	if code != http.StatusOK {
		t.Errorf("ANY with one match should pass, got %d", code)
	}
	code = runMiddleware(t, RBACMiddlewareAny(PermissionTaskCreate, PermissionUserDelete), RoleViewer)
	if code != http.StatusForbidden {
		t.Errorf("ANY with no match should deny, got %d", code)
	}
}

func TestRBACMiddlewareAll(t *testing.T) {
	// admin has both; ALL should pass.
	code := runMiddleware(t, RBACMiddlewareAll(PermissionTaskCreate, PermissionUserDelete), RoleAdmin)
	if code != http.StatusOK {
		t.Errorf("ALL for admin should pass, got %d", code)
	}
	// developer has task:create but not user:delete; ALL should deny.
	code = runMiddleware(t, RBACMiddlewareAll(PermissionTaskCreate, PermissionUserDelete), RoleDeveloper)
	if code != http.StatusForbidden {
		t.Errorf("ALL for developer should deny, got %d", code)
	}
}

func TestRBACMiddlewareWithResource_OwnerCheck(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	// developer has task:update; resource-owner check should additionally
	// restrict access to resources whose owner matches the user.
	r.PUT("/r/:owner", func(c *gin.Context) {
		u := &User{Username: "alice", Role: RoleDeveloper}
		c.Set("user", u)
		c.Next()
	}, RBACMiddlewareWithResource(PermissionTaskUpdate, func(c *gin.Context) string {
		return c.Param("owner")
	}), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	// alice owns the resource
	req := httptest.NewRequest(http.MethodPut, "/r/alice", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("owner match: got %d, want 200", w.Code)
	}

	// alice does NOT own this one
	req = httptest.NewRequest(http.MethodPut, "/r/bob", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Errorf("non-owner: got %d, want 403", w.Code)
	}
}

// ---------------------------------------------------------------------------
// User helpers
// ---------------------------------------------------------------------------

func TestUser_HasPermission(t *testing.T) {
	u := &User{Role: RoleAdmin}
	if !u.HasPermission(PermissionUserDelete) {
		t.Error("admin user should have user:delete")
	}
	u2 := &User{Role: RoleViewer}
	if u2.HasPermission(PermissionUserDelete) {
		t.Error("viewer should not have user:delete")
	}
}

func TestUser_CanAccessResource(t *testing.T) {
	admin := &User{Role: RoleAdmin, Username: "root"}
	if !admin.CanAccessResource("anyone") {
		t.Error("admin can access anything")
	}
	owner := &User{Role: RoleOperator, Username: "alice"}
	if !owner.CanAccessResource("alice") {
		t.Error("owner should access own resource")
	}
	if owner.CanAccessResource("bob") {
		t.Error("non-owner should NOT access other's resource")
	}
}

func TestParseNamespaceIDs_Errors(t *testing.T) {
	// garbage input → error
	if _, err := ParseNamespaceIDs("not-json-or-csv"); err == nil {
		t.Error("expected error for garbage input")
	}
	// invalid JSON array (number > int64 range)
	if _, err := ParseNamespaceIDs("[9999999999999999999999]"); err == nil {
		t.Error("expected overflow error")
	}
}