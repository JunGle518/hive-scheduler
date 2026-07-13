package admin

import (
	"fmt"
	"os"
	"sync"

	"gopkg.in/yaml.v3"
)

// RoleConfig represents the structure of rbac.yaml.
type RoleConfig struct {
	Roles map[string][]string `yaml:"roles"`
}

// roleConfigOnce ensures we load rbac.yaml exactly once.
var (
	roleConfigOnce sync.Once
	roleConfig     RoleConfig
	roleConfigPath = "configs/rbac.yaml"
)

// SetRBACConfigPath overrides the default rbac.yaml path.
// Intended for tests and for cmd/gateway/main.go to inject the
// resolved location.
func SetRBACConfigPath(path string) {
	roleConfigPath = path
	roleConfigOnce = sync.Once{}
	roleConfig = RoleConfig{}
}

// LoadRBACConfig parses rbac.yaml and returns the role → permissions map.
// It loads from disk on first call; subsequent calls return the cached result.
// Returns an error if the file is missing or malformed.
func LoadRBACConfig() (map[string][]Permission, error) {
	var loadErr error
	roleConfigOnce.Do(func() {
		data, err := os.ReadFile(roleConfigPath)
		if err != nil {
			loadErr = fmt.Errorf("read rbac config %s: %w", roleConfigPath, err)
			return
		}
		if err := yaml.Unmarshal(data, &roleConfig); err != nil {
			loadErr = fmt.Errorf("parse rbac config: %w", err)
			return
		}
	})
	if loadErr != nil {
		return nil, loadErr
	}

	out := make(map[string][]Permission, len(roleConfig.Roles))
	for role, perms := range roleConfig.Roles {
		out[role] = make([]Permission, 0, len(perms))
		for _, p := range perms {
			out[role] = append(out[role], Permission(p))
		}
	}
	return out, nil
}

// ReloadRBACConfig forces a re-read of rbac.yaml on next LoadRBACConfig call.
// Useful for SIGHUP-driven hot reload.
func ReloadRBACConfig() {
	roleConfigOnce = sync.Once{}
	roleConfig = RoleConfig{}
}
