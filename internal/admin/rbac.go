package admin

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// Role constants
const (
	RoleAdmin     = "admin"
	RoleDeveloper = "developer"
	RoleOperator  = "operator"
	RoleViewer    = "viewer"
)

// Permission constants
const (
	PermissionNamespaceCreate = "namespace:create"
	PermissionNamespaceUpdate = "namespace:update"
	PermissionNamespaceDelete = "namespace:delete"
	PermissionNamespaceView   = "namespace:view"

	PermissionTaskCreate  = "task:create"
	PermissionTaskUpdate  = "task:update"
	PermissionTaskDelete  = "task:delete"
	PermissionTaskExecute = "task:execute"
	PermissionTaskView    = "task:view"

	PermissionDAGCreate  = "dag:create"
	PermissionDAGUpdate  = "dag:update"
	PermissionDAGDelete  = "dag:delete"
	PermissionDAGExecute = "dag:execute"
	PermissionDAGView    = "dag:view"

	PermissionExecutorView   = "executor:view"
	PermissionExecutorManage = "executor:manage"

	PermissionUserCreate = "user:create"
	PermissionUserUpdate = "user:update"
	PermissionUserDelete = "user:delete"
	PermissionUserView   = "user:view"

	PermissionAlertManage = "alert:manage"
	PermissionAlertView   = "alert:view"

	PermissionAuditView = "audit:view"

	PermissionMetricsView = "metrics:view"
)

// RolePermissions maps roles to their allowed permissions
var RolePermissions = map[string][]Permission{
	RoleAdmin: {
		PermissionNamespaceCreate, PermissionNamespaceUpdate, PermissionNamespaceDelete, PermissionNamespaceView,
		PermissionTaskCreate, PermissionTaskUpdate, PermissionTaskDelete, PermissionTaskExecute, PermissionTaskView,
		PermissionDAGCreate, PermissionDAGUpdate, PermissionDAGDelete, PermissionDAGExecute, PermissionDAGView,
		PermissionExecutorView, PermissionExecutorManage,
		PermissionUserCreate, PermissionUserUpdate, PermissionUserDelete, PermissionUserView,
		PermissionAlertManage, PermissionAlertView,
		PermissionAuditView,
		PermissionMetricsView,
	},
	RoleDeveloper: {
		PermissionNamespaceView,
		PermissionTaskCreate, PermissionTaskUpdate, PermissionTaskExecute, PermissionTaskView,
		PermissionDAGCreate, PermissionDAGUpdate, PermissionDAGExecute, PermissionDAGView,
		PermissionExecutorView,
		PermissionAlertView,
		PermissionMetricsView,
	},
	RoleOperator: {
		PermissionNamespaceView,
		PermissionTaskExecute, PermissionTaskView,
		PermissionDAGExecute, PermissionDAGView,
		PermissionExecutorView,
		PermissionAlertView,
		PermissionMetricsView,
	},
	RoleViewer: {
		PermissionNamespaceView,
		PermissionTaskView,
		PermissionDAGView,
		PermissionExecutorView,
		PermissionAlertView,
		PermissionMetricsView,
	},
}

// Permission groups for easier checking
var PermissionGroups = map[string][]Permission{
	"namespace": {
		PermissionNamespaceCreate, PermissionNamespaceUpdate, PermissionNamespaceDelete, PermissionNamespaceView,
	},
	"task": {
		PermissionTaskCreate, PermissionTaskUpdate, PermissionTaskDelete, PermissionTaskExecute, PermissionTaskView,
	},
	"dag": {
		PermissionDAGCreate, PermissionDAGUpdate, PermissionDAGDelete, PermissionDAGExecute, PermissionDAGView,
	},
	"executor": {
		PermissionExecutorView, PermissionExecutorManage,
	},
	"user": {
		PermissionUserCreate, PermissionUserUpdate, PermissionUserDelete, PermissionUserView,
	},
	"alert": {
		PermissionAlertManage, PermissionAlertView,
	},
	"audit": {
		PermissionAuditView,
	},
	"metrics": {
		PermissionMetricsView,
	},
}

// CheckPermission checks if a role has a specific permission.
// Tries the YAML-loaded config first; falls back to the built-in
// RolePermissions map if the config file is missing (e.g. tests).
func CheckPermission(role, permission string) bool {
	perms, exists := getEffectivePermissions(role)
	if !exists {
		return false
	}

	for _, p := range perms {
		if string(p) == permission {
			return true
		}
	}

	return false
}

// CheckAnyPermission checks if a role has any of the specified permissions
func CheckAnyPermission(role string, permissions ...string) bool {
	for _, p := range permissions {
		if CheckPermission(role, p) {
			return true
		}
	}
	return false
}

// CheckAllPermissions checks if a role has all of the specified permissions
func CheckAllPermissions(role string, permissions ...string) bool {
	for _, p := range permissions {
		if !CheckPermission(role, p) {
			return false
		}
	}
	return true
}

// HasPermissionInGroup checks if a role has any permission in a group
func HasPermissionInGroup(role, group string) bool {
	permissions, exists := PermissionGroups[group]
	if !exists {
		return false
	}

	for _, p := range permissions {
		if CheckPermission(role, string(p)) {
			return true
		}
	}
	return false
}

// GetRolePermissions returns all permissions for a role
func GetRolePermissions(role string) []Permission {
	if permissions, exists := RolePermissions[role]; exists {
		result := make([]Permission, len(permissions))
		copy(result, permissions)
		return result
	}
	return []Permission{}
}

// Permission declaration type
type Permission string

// String returns the string representation of a permission
func (p Permission) String() string {
	return string(p)
}

// Contains checks if a permission list contains a specific permission
func ContainsPermission(permissions []Permission, target Permission) bool {
	for _, p := range permissions {
		if p == target {
			return true
		}
	}
	return false
}

// RBACMiddleware creates a Gin middleware for permission checking
func RBACMiddleware(required Permission) gin.HandlerFunc {
	return func(c *gin.Context) {
		user, exists := c.Get("user")
		if !exists {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}

		u, ok := user.(*User)
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid user"})
			return
		}

		// Admin has all permissions
		if u.Role == RoleAdmin {
			c.Next()
			return
		}

		// Check if user has the required permission
		if !CheckPermission(u.Role, string(required)) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"error":   "permission denied",
				"require": string(required),
				"role":    u.Role,
			})
			return
		}

		c.Next()
	}
}

// RBACMiddlewareAny creates a middleware that allows access if user has any of the permissions
func RBACMiddlewareAny(permissions ...Permission) gin.HandlerFunc {
	return func(c *gin.Context) {
		user, exists := c.Get("user")
		if !exists {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}

		u, ok := user.(*User)
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid user"})
			return
		}

		// Admin has all permissions
		if u.Role == RoleAdmin {
			c.Next()
			return
		}

		// Check if user has any of the required permissions
		if !CheckAnyPermission(u.Role, toStringSlice(permissions)...) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"error":    "permission denied",
				"required": permissions,
				"role":     u.Role,
			})
			return
		}

		c.Next()
	}
}

// RBACMiddlewareAll creates a middleware that allows access only if user has all permissions
func RBACMiddlewareAll(permissions ...Permission) gin.HandlerFunc {
	return func(c *gin.Context) {
		user, exists := c.Get("user")
		if !exists {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}

		u, ok := user.(*User)
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid user"})
			return
		}

		// Admin has all permissions
		if u.Role == RoleAdmin {
			c.Next()
			return
		}

		// Check if user has all of the required permissions
		if !CheckAllPermissions(u.Role, toStringSlice(permissions)...) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"error":    "permission denied",
				"required": permissions,
				"role":     u.Role,
			})
			return
		}

		c.Next()
	}
}

// RBACMiddlewareWithResource creates a middleware that checks permission with resource ownership
func RBACMiddlewareWithResource(required Permission, getResourceOwner func(c *gin.Context) string) gin.HandlerFunc {
	return func(c *gin.Context) {
		user, exists := c.Get("user")
		if !exists {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}

		u, ok := user.(*User)
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid user"})
			return
		}

		// Admin has all permissions
		if u.Role == RoleAdmin {
			c.Next()
			return
		}

		// Check basic permission
		if !CheckPermission(u.Role, string(required)) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"error":   "permission denied",
				"require": string(required),
				"role":    u.Role,
			})
			return
		}

		// Check resource ownership if function provided
		if getResourceOwner != nil {
			owner := getResourceOwner(c)
			if owner != "" && owner != u.Username && u.Role != RoleAdmin {
				// Non-admin users can only modify their own resources
				// unless they have admin permissions
				if !CheckPermission(u.Role, PermissionNamespaceCreate) {
					c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
						"error":   "permission denied: not resource owner",
						"owner":   owner,
						"current": u.Username,
					})
					return
				}
			}
		}

		c.Next()
	}
}

// toStringSlice converts Permission slice to string slice
func toStringSlice(permissions []Permission) []string {
	result := make([]string, len(permissions))
	for i, p := range permissions {
		result[i] = string(p)
	}
	return result
}

// RoleHierarchy defines the hierarchy of roles (higher role includes lower role permissions)
var RoleHierarchy = map[string]int{
	RoleViewer:    1,
	RoleOperator:  2,
	RoleDeveloper: 3,
	RoleAdmin:     4,
}

// IsRoleHigherOrEqual checks if role1 is higher or equal to role2 in the hierarchy
func IsRoleHigherOrEqual(role1, role2 string) bool {
	h1, ok1 := RoleHierarchy[role1]
	h2, ok2 := RoleHierarchy[role2]
	if !ok1 || !ok2 {
		return false
	}
	return h1 >= h2
}

// GetRolesAbove returns all roles above the given role in the hierarchy
func GetRolesAbove(role string) []string {
	h, ok := RoleHierarchy[role]
	if !ok {
		return nil
	}

	var roles []string
	for r, h2 := range RoleHierarchy {
		if h2 > h {
			roles = append(roles, r)
		}
	}
	return roles
}

// ValidateRole checks if a role is valid
func ValidateRole(role string) bool {
	_, exists := RolePermissions[role]
	return exists
}

// FilterByPermission filters resources based on user permissions
func FilterByPermission[T any](role string, resources []T, canView func(T) bool) []T {
	// Admin and developer can view all
	if role == RoleAdmin || role == RoleDeveloper {
		return resources
	}

	// Others can only view their own
	var filtered []T
	for _, r := range resources {
		if canView(r) {
			filtered = append(filtered, r)
		}
	}
	return filtered
}

// User represents a user in the system
type User struct {
	ID           int64   `json:"id"`
	Username     string  `json:"username"`
	Password     string  `json:"-"`
	Email        string  `json:"email"`
	Role         string  `json:"role"`
	NamespaceIDs []int64 `json:"namespace_ids"`
	Enabled      bool    `json:"enabled"`
	CreatedAt    string  `json:"created_at"`
	UpdatedAt    string  `json:"updated_at"`
}

// CanAccessNamespace checks if a user can access a specific namespace
func (u *User) CanAccessNamespace(namespaceID int64) bool {
	if u.Role == RoleAdmin {
		return true
	}

	for _, id := range u.NamespaceIDs {
		if id == namespaceID {
			return true
		}
	}
	return false
}

// CanAccessResource checks if a user can access a resource based on ownership
func (u *User) CanAccessResource(resourceOwner string) bool {
	if u.Role == RoleAdmin {
		return true
	}
	return u.Username == resourceOwner
}

// HasPermission checks if the user has a specific permission
func (u *User) HasPermission(permission string) bool {
	return CheckPermission(u.Role, permission)
}

// AuditLogEntry represents an audit log entry
type AuditLogEntry struct {
	ID          int64  `json:"id"`
	UserID      int64  `json:"user_id"`
	NamespaceID int64  `json:"namespace_id"`
	Operator    string `json:"operator"`
	Action      string `json:"action"`
	Resource    string `json:"resource"`
	ResourceID  string `json:"resource_id"`
	Detail      string `json:"detail"`
	IP          string `json:"ip"`
	CreatedAt   string `json:"created_at"`
}

// LogAudit is defined in audit_logger.go as a thin wrapper over the
// global AuditLogger (installed via SetGlobalAuditLogger). The legacy
// signature is preserved for backwards compatibility with existing
// handler call sites.

// ParseNamespaceIDs parses a JSON array of namespace IDs.
// Accepts either a JSON array (e.g. "[1,2,3]") or a comma-separated
// string (e.g. "1,2,3") for backward compatibility.
func ParseNamespaceIDs(jsonStr string) ([]int64, error) {
	jsonStr = strings.TrimSpace(jsonStr)
	if jsonStr == "" {
		return nil, nil
	}

	// Fast path: pure JSON array
	if strings.HasPrefix(jsonStr, "[") {
		var ids []int64
		if err := json.Unmarshal([]byte(jsonStr), &ids); err != nil {
			return nil, fmt.Errorf("invalid namespace_ids JSON: %w", err)
		}
		return ids, nil
	}

	// Fallback: comma-separated
	var ids []int64
	for _, part := range strings.Split(jsonStr, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid namespace_id %q: %w", part, err)
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// BuildNamespaceFilter builds SQL filter for namespace access.
// Returns (filterClause, args) so callers can bind parameters safely.
//
// Example:
//
//	clause, args := BuildNamespaceFilter(user, "t.")
//	sql := "SELECT * FROM hive_task t WHERE 1=1" + clause
//	db.Select(&tasks, sql, args...)
func BuildNamespaceFilter(user *User, tableAlias string) (string, []interface{}) {
	if user.Role == RoleAdmin {
		return "", nil
	}

	if user == nil || len(user.NamespaceIDs) == 0 {
		// No namespace assigned → see nothing.
		return " AND 1=0", nil
	}

	alias := strings.ReplaceAll(tableAlias, ".", "_")
	placeholders := make([]string, 0, len(user.NamespaceIDs))
	args := make([]interface{}, 0, len(user.NamespaceIDs))
	for _, nsID := range user.NamespaceIDs {
		placeholders = append(placeholders, alias+"namespace_id = ?")
		args = append(args, nsID)
	}

	return " AND (" + strings.Join(placeholders, " OR ") + ")", args
}

// getEffectivePermissions returns the permission set for a role.
// Order of preference:
//  1. YAML-loaded config (rbac.yaml) — runtime configurable
//  2. Built-in RolePermissions map — fallback for tests / missing config
func getEffectivePermissions(role string) ([]Permission, bool) {
	cfg, err := LoadRBACConfig()
	if err == nil {
		if perms, ok := cfg[role]; ok {
			return perms, true
		}
		// role is configured-but-missing → do NOT fall back, that would
		// silently grant extra permissions. Treat as denied.
		return nil, false
	}
	perms, ok := RolePermissions[role]
	return perms, ok
}
