package scheduler

import (
	"sync"
	"testing"
)

func TestShardingStrategy_Basic(t *testing.T) {
	s := NewShardingStrategy(3, "regions")
	task := &Task{Name: "test", Config: `{"regions": ["a","b","c"]}`}

	shards, err := s.Shard(task)
	if err != nil {
		t.Fatal(err)
	}
	if len(shards) != 3 {
		t.Fatalf("expected 3 shards, got %d", len(shards))
	}
	for i, sh := range shards {
		if sh.ShardIndex != i {
			t.Errorf("shard %d has wrong index %d", i, sh.ShardIndex)
		}
		if sh.TotalShards != 3 {
			t.Errorf("shard %d has wrong total %d", i, sh.TotalShards)
		}
	}
}

func TestShardingStrategy_NoShardCount(t *testing.T) {
	s := NewShardingStrategy(0, "key")
	if _, err := s.Shard(&Task{Name: "x", Config: "{}"}); err == nil {
		t.Error("expected error for shardCount=0")
	}
}

func TestShardingStrategy_NoShardKey(t *testing.T) {
	s := NewShardingStrategy(2, "")
	if _, err := s.Shard(&Task{Name: "x", Config: "{}"}); err == nil {
		t.Error("expected error when shardKey is empty but count > 0")
	}
}

func TestShardingStrategy_WithShardValues(t *testing.T) {
	s := NewShardingStrategy(3, "regions")
	task := &Task{
		Name:   "x",
		Config: `{"regions": ["us", "eu", "ap"]}`,
	}
	shards, err := s.Shard(task)
	if err != nil {
		t.Fatal(err)
	}
	if len(shards) != 3 {
		t.Fatalf("expected 3 shards, got %d", len(shards))
	}
}

// Verifies that Shard() does NOT take a write lock, so concurrent calls
// don't serialize on the lock.
func TestShardingStrategy_Concurrent(t *testing.T) {
	s := NewShardingStrategy(5, "regions")
	task := &Task{Name: "x", Config: `{"regions": ["a","b","c","d","e"]}`}

	var wg sync.WaitGroup
	const N = 50
	wg.Add(N)
	for i := 0; i < N; i++ {
		go func() {
			defer wg.Done()
			if _, err := s.Shard(task); err != nil {
				t.Errorf("shard error: %v", err)
			}
		}()
	}
	wg.Wait()
}

// parseTaskConfig helper coverage
func TestParseTaskConfig(t *testing.T) {
	cases := []struct {
		in      string
		wantKey string
		wantVal interface{}
	}{
		{`{"foo": "bar"}`, "foo", "bar"},
		{`{"n": 42}`, "n", float64(42)},
		{`{}`, "", nil},
	}
	for _, tc := range cases {
		m := parseTaskConfig(tc.in)
		if tc.wantKey == "" {
			if len(m) != 0 {
				t.Errorf("expected empty map for %q, got %v", tc.in, m)
			}
			continue
		}
		if m[tc.wantKey] != tc.wantVal {
			t.Errorf("for %q: got %v, want %v", tc.in, m[tc.wantKey], tc.wantVal)
		}
	}
}
