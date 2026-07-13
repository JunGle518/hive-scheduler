package scheduler

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"sync"
)

// ShardingStrategy defines how to shard a task
type ShardingStrategy struct {
	shardCount int
	shardKey   string
	mu         sync.RWMutex
}

// ShardTask represents a single shard of a task
type ShardTask struct {
	TaskID      string                 `json:"task_id"`
	TotalShards int                    `json:"total_shards"`
	ShardIndex  int                    `json:"shard_index"`
	ShardParams map[string]interface{} `json:"shard_params"`
}

// ExecuteResult represents the result of a task execution
type ExecuteResult struct {
	Success    bool                   `json:"success"`
	Output     string                 `json:"output"`
	Error      string                 `json:"error"`
	ExitCode   int                    `json:"exit_code"`
	DurationMs int64                  `json:"duration_ms"`
	Data       map[string]interface{} `json:"data"`
	ShardIndex int                    `json:"shard_index,omitempty"`
}

// NewShardingStrategy creates a new sharding strategy
func NewShardingStrategy(shardCount int, shardKey string) *ShardingStrategy {
	return &ShardingStrategy{
		shardCount: shardCount,
		shardKey:   shardKey,
	}
}

// Shard partitions a task into multiple shard tasks.
// Read-only: takes a read lock so concurrent Shard() calls don't serialize.
func (s *ShardingStrategy) Shard(task *Task) ([]*ShardTask, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.shardCount <= 0 {
		return nil, fmt.Errorf("shard count must be positive")
	}

	if s.shardKey == "" {
		return nil, fmt.Errorf("shard key is required")
	}

	shards := make([]*ShardTask, s.shardCount)

	// Get the sharding field value from task config
	config := parseTaskConfig(task.Config)
	shardValues, ok := config[s.shardKey]
	if !ok {
		// If no sharding key found, create equal shards with no specific params
		for i := 0; i < s.shardCount; i++ {
			shards[i] = &ShardTask{
				TaskID:      task.Name,
				TotalShards: s.shardCount,
				ShardIndex:  i,
				ShardParams: map[string]interface{}{},
			}
		}
		return shards, nil
	}

	// Handle different types of shard values
	switch v := shardValues.(type) {
	case []interface{}:
		// Direct list of values to shard across
		valueCount := len(v)
		for i := 0; i < s.shardCount; i++ {
			start := (i * valueCount) / s.shardCount
			end := ((i + 1) * valueCount) / s.shardCount
			shardParams := map[string]interface{}{
				s.shardKey: v[start:end],
			}
			shards[i] = &ShardTask{
				TaskID:      task.Name,
				TotalShards: s.shardCount,
				ShardIndex:  i,
				ShardParams: shardParams,
			}
		}
	case []string:
		valueCount := len(v)
		for i := 0; i < s.shardCount; i++ {
			start := (i * valueCount) / s.shardCount
			end := ((i + 1) * valueCount) / s.shardCount
			shardParams := map[string]interface{}{
				s.shardKey: v[start:end],
			}
			shards[i] = &ShardTask{
				TaskID:      task.Name,
				TotalShards: s.shardCount,
				ShardIndex:  i,
				ShardParams: shardParams,
			}
		}
	case string:
		// String value - use hash to determine shard
		hash := s.hashString(v)
		primaryShard := int(hash % uint32(s.shardCount))
		for i := 0; i < s.shardCount; i++ {
			shards[i] = &ShardTask{
				TaskID:      task.Name,
				TotalShards: s.shardCount,
				ShardIndex:  i,
				ShardParams: map[string]interface{}{
					s.shardKey:     v,
					"is_primary":   i == primaryShard,
					"shard_bucket": int(hash % uint32(s.shardCount)),
				},
			}
		}
	case int, int64:
		// Numeric value - use hash
		hash := s.hashValue(v)
		primaryShard := int(hash % uint32(s.shardCount))
		for i := 0; i < s.shardCount; i++ {
			shards[i] = &ShardTask{
				TaskID:      task.Name,
				TotalShards: s.shardCount,
				ShardIndex:  i,
				ShardParams: map[string]interface{}{
					s.shardKey:   v,
					"is_primary": i == primaryShard,
				},
			}
		}
	default:
		// Unknown type, create equal shards
		for i := 0; i < s.shardCount; i++ {
			shards[i] = &ShardTask{
				TaskID:      task.Name,
				TotalShards: s.shardCount,
				ShardIndex:  i,
				ShardParams: map[string]interface{}{},
			}
		}
	}

	return shards, nil
}

// MergeResults combines results from all shards
func (s *ShardingStrategy) MergeResults(results []*ExecuteResult) (*ExecuteResult, error) {
	if len(results) == 0 {
		return &ExecuteResult{
			Success: true,
			Data:    map[string]interface{}{},
		}, nil
	}

	merged := &ExecuteResult{
		Success:    true,
		Data:       map[string]interface{}{},
		Output:     "",
		DurationMs: 0,
	}

	var totalOutput string
	allSuccess := true

	for _, result := range results {
		if !result.Success {
			allSuccess = false
		}
		merged.DurationMs += result.DurationMs
		totalOutput += result.Output + "\n"

		// Merge data maps
		for k, v := range result.Data {
			merged.Data[k] = v
		}
	}

	// Track shard results
	merged.Data["shard_count"] = len(results)
	merged.Data["all_success"] = allSuccess

	// Collect per-shard outputs
	shardOutputs := make(map[int]string)
	for _, result := range results {
		shardOutputs[result.ShardIndex] = result.Output
	}
	merged.Data["shard_outputs"] = shardOutputs

	merged.Success = allSuccess
	merged.Output = totalOutput

	if !allSuccess {
		merged.Error = "one or more shards failed"
	}

	return merged, nil
}

// hashString computes a hash of a string for sharding
func (s *ShardingStrategy) hashString(sval string) uint32 {
	h := fnv.New32a()
	h.Write([]byte(sval))
	return h.Sum32()
}

// hashValue computes a hash of a value for sharding
func (s *ShardingStrategy) hashValue(val interface{}) uint32 {
	h := fnv.New32a()
	switch v := val.(type) {
	case int:
		h.Write([]byte(fmt.Sprintf("%d", v)))
	case int64:
		h.Write([]byte(fmt.Sprintf("%d", v)))
	default:
		h.Write([]byte(fmt.Sprintf("%v", v)))
	}
	return h.Sum32()
}

// parseTaskConfig parses task configuration JSON. Returns an empty map
// on empty input or malformed JSON (callers handle the empty-map case as
// "no sharding key found" which falls back to equal shards).
func parseTaskConfig(configStr string) map[string]interface{} {
	if configStr == "" {
		return make(map[string]interface{})
	}
	var config map[string]interface{}
	if err := json.Unmarshal([]byte(configStr), &config); err != nil {
		return make(map[string]interface{})
	}
	if config == nil {
		config = make(map[string]interface{})
	}
	return config
}

// HashBasedShardingStrategy shards based on hash of a specific field
type HashBasedShardingStrategy struct {
	shardCount int
	shardKey   string
}

// NewHashBasedShardingStrategy creates a hash-based sharding strategy
func NewHashBasedShardingStrategy(shardCount int, shardKey string) *HashBasedShardingStrategy {
	return &HashBasedShardingStrategy{
		shardCount: shardCount,
		shardKey:   shardKey,
	}
}

// GetShardIndex returns the shard index for a given key value
func (s *HashBasedShardingStrategy) GetShardIndex(keyValue string) int {
	h := fnv.New32a()
	h.Write([]byte(keyValue))
	return int(h.Sum32() % uint32(s.shardCount))
}

// RangeBasedShardingStrategy shards based on ranges
type RangeBasedShardingStrategy struct {
	ranges []string
}

// NewRangeBasedShardingStrategy creates a range-based sharding strategy
func NewRangeBasedShardingStrategy(ranges []string) *RangeBasedShardingStrategy {
	return &RangeBasedShardingStrategy{
		ranges: ranges,
	}
}

// GetShardIndex returns the shard index for a given key value
func (s *RangeBasedShardingStrategy) GetShardIndex(keyValue string) int {
	for i, r := range s.ranges {
		if keyValue < r {
			return i
		}
	}
	return len(s.ranges)
}

// ConsistentHashShardingStrategy uses consistent hashing for sharding
type ConsistentHashShardingStrategy struct {
	shardCount   int
	nodes        []string
	virtualNodes int
	mu           sync.RWMutex
}

// NewConsistentHashShardingStrategy creates a consistent hash sharding strategy
func NewConsistentHashShardingStrategy(shardCount int) *ConsistentHashShardingStrategy {
	return &ConsistentHashShardingStrategy{
		shardCount:   shardCount,
		virtualNodes: 150, // Number of virtual nodes per physical node
	}
}

// AddNode adds a node to the consistent hash ring
func (s *ConsistentHashShardingStrategy) AddNode(nodeID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nodes = append(s.nodes, nodeID)
}

// RemoveNode removes a node from the consistent hash ring
func (s *ConsistentHashShardingStrategy) RemoveNode(nodeID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, node := range s.nodes {
		if node == nodeID {
			s.nodes = append(s.nodes[:i], s.nodes[i+1:]...)
			break
		}
	}
}

// GetShardIndex returns the shard index for a given key value
func (s *ConsistentHashShardingStrategy) GetShardIndex(keyValue string) int {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if len(s.nodes) == 0 {
		return 0
	}

	h := fnv.New32a()
	h.Write([]byte(keyValue))
	hash := int(h.Sum32())

	// Simple modulo-based distribution
	return hash % len(s.nodes)
}
