package admin

import (
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// randomString
// ---------------------------------------------------------------------------

func TestRandomString_HasExpectedLength(t *testing.T) {
	for _, n := range []int{0, 1, 4, 8, 16, 64, 100} {
		got := randomString(n)
		if len(got) != n {
			t.Errorf("randomString(%d) length = %d, want %d", n, len(got), n)
		}
	}
}

func TestRandomString_OnlyAllowedChars(t *testing.T) {
	const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	for i := 0; i < 50; i++ {
		got := randomString(64)
		for _, c := range got {
			if !strings.ContainsRune(letters, c) {
				t.Errorf("randomString returned char %q outside alphabet", c)
				break
			}
		}
	}
}

func TestRandomString_DistinctValuesAreLikely(t *testing.T) {
	// Two consecutive random strings of length 16 should not collide
	// in 1000 trials with overwhelming probability. (Build tag: none,
	// runs in <10ms.)
	const trials = 1000
	seen := make(map[string]struct{}, trials)
	for i := 0; i < trials; i++ {
		got := randomString(16)
		if _, dup := seen[got]; dup {
			t.Fatalf("randomString collided on trial %d: %q", i, got)
		}
		seen[got] = struct{}{}
	}
}

// ---------------------------------------------------------------------------
// generateInstanceID
// ---------------------------------------------------------------------------

func TestGenerateInstanceID_HasInstPrefix(t *testing.T) {
	got := generateInstanceID()
	if !strings.HasPrefix(got, "inst-") {
		t.Errorf("instance ID missing 'inst-' prefix: %q", got)
	}
}

func TestGenerateInstanceID_HasCorrectShape(t *testing.T) {
	// inst-YYYYMMDDHHMMSS-XXXXXXXX (13 chars of timestamp + 8 chars of random)
	got := generateInstanceID()
	// Drop prefix; expect YYYYMMDDHHMMSS-XXXXXXXX
	body := strings.TrimPrefix(got, "inst-")
	parts := strings.Split(body, "-")
	if len(parts) != 2 {
		t.Fatalf("expected 2 parts separated by '-', got %d: %q", len(parts), body)
	}
	if len(parts[0]) != 14 { // YYYYMMDDHHMMSS
		t.Errorf("timestamp part length = %d, want 14 (YYYYMMDDHHMMSS): %q", len(parts[0]), parts[0])
	}
	if len(parts[1]) != 8 {
		t.Errorf("random part length = %d, want 8: %q", len(parts[1]), parts[1])
	}
}

func TestGenerateInstanceID_DistinctCallsDiffer(t *testing.T) {
	// At least one of two calls must have a different random suffix.
	a := generateInstanceID()
	b := generateInstanceID()
	if a == b {
		t.Errorf("two consecutive IDs identical: %q", a)
	}
}

// ---------------------------------------------------------------------------
// parseConfig
// ---------------------------------------------------------------------------

func TestParseConfig_ValidJSON(t *testing.T) {
	cfg, err := parseConfig(`{"type":"shell","data":"{\"command\":\"ls\"}"}`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if cfg.Type != "shell" {
		t.Errorf("Type: got %q", cfg.Type)
	}
	if !strings.Contains(cfg.Data, "ls") {
		t.Errorf("Data: got %q", cfg.Data)
	}
}

func TestParseConfig_InvalidJSON(t *testing.T) {
	if _, err := parseConfig(`not json`); err == nil {
		t.Error("malformed JSON must fail")
	}
	if _, err := parseConfig(`{"type":`); err == nil {
		t.Error("truncated JSON must fail")
	}
	if _, err := parseConfig(``); err == nil {
		t.Error("empty string must fail")
	}
}

func TestParseConfig_PreservesNestedJSONStringField(t *testing.T) {
	// Data is a JSON-encoded string (typical for tasks whose config
	// payload is itself JSON), so quotes must be preserved verbatim.
	raw := `{"type":"http","data":"{\"url\":\"https://x.y/z\",\"method\":\"GET\"}"}`
	cfg, err := parseConfig(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !strings.Contains(cfg.Data, `https://x.y/z`) {
		t.Errorf("nested URL lost: %q", cfg.Data)
	}
}

func TestParseConfig_ExtraFieldsAreIgnored(t *testing.T) {
	cfg, err := parseConfig(`{"type":"shell","data":"x","extra":"ignored"}`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if cfg.Type != "shell" {
		t.Errorf("Type: got %q", cfg.Type)
	}
}
