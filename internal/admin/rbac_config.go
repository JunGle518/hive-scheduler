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

// roleConfigMu guards roleConfig; the YAML load happens at most once
// per process unless ReloadRBACConfig() is called.
var (
	roleConfigMu  sync.RWMutex
	roleConfig    RoleConfig
	roleConfigPath = "configs/rbac.yaml"
)

// SetRBACConfigPath overrides the default rbac.yaml path.
// Intended for tests and for cmd/gateway/main.go to inject the
// resolved location.
func SetRBACConfigPath(path string) {
	roleConfigMu.Lock()
	defer roleConfigMu.Unlock()
	roleConfigPath = path
	roleConfig = RoleConfig{}
}

// LoadRBACConfig parses rbac.yaml and returns the role → permissions map.
// It loads from disk on first call; subsequent calls return the cached
// result unless the load failed, in which case callers can call
// ReloadRBACConfig() to retry. Returning an error is intentionally
// cheap and race-free.
func LoadRBACConfig() (map[string][]Permission, error) {
	roleConfigMu.RLock()
	cached := roleConfig.Roles != nil
	roleConfigMu.RUnlock()
	if cached {
		return toPermMap(roleConfig.Roles), nil
	}

	roleConfigMu.Lock()
	defer roleConfigMu.Unlock()
	// double-check after acquiring the write lock
	if roleConfig.Roles != nil {
		return toPermMap(roleConfig.Roles), nil
	}
	data, err := os.ReadFile(roleConfigPath)
	if err != nil {
		return nil, fmt.Errorf("read rbac config %s: %w", roleConfigPath, err)
	}
	var cfg RoleConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse rbac config: %w", err)
	}
	roleConfig = cfg
	return toPermMap(roleConfig.Roles), nil
}

func toPermMap(roles map[string][]string) map[string][]Permission {
	out := make(map[string][]Permission, len(roles))
	for role, perms := range roles {
		out[role] = make([]Permission, 0, len(perms))
		for _, p := range perms {
			out[role] = append(out[role], Permission(p))
		}
	}
	return out
}

// ReloadRBACConfig forces a re-read of rbac.yaml on next LoadRBACConfig call.
// Useful for SIGHUP-driven hot reload.
func ReloadRBACConfig() {
	roleConfigMu.Lock()
	defer roleConfigMu.Unlock()
	roleConfig = RoleConfig{}
}
