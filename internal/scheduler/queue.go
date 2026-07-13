package scheduler

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/go-redis/redis/v8"
	"go.uber.org/zap"

	"github.com/hive-scheduler/hive-scheduler/pkg/metrics"
)

// TaskQueue is a priority queue implemented using Redis sorted sets
type TaskQueue struct {
	redis  *redis.Client
	logger *zap.Logger
}

// NewTaskQueue creates a new task queue
func NewTaskQueue(redis *redis.Client, logger *zap.Logger) *TaskQueue {
	return &TaskQueue{
		redis:  redis,
		logger: logger,
	}
}

// Enqueue adds a task to the queue with a given priority
// Priority: 0 = P0 (highest), 1 = P1, 2 = P2, 3 = P3 (lowest)
func (q *TaskQueue) Enqueue(ctx context.Context, task *Task, priority int) error {
	queueKey := fmt.Sprintf("hive:task:queue:p%d", priority)

	data, err := json.Marshal(task)
	if err != nil {
		return fmt.Errorf("failed to marshal task: %w", err)
	}

	// Use task ID as member to avoid duplicates
	// Score is the next_run_time timestamp
	score := float64(task.NextRunTime.Unix())
	member := fmt.Sprintf("%d:%s", task.ID, data)

	_, err = q.redis.ZAdd(ctx, queueKey, &redis.Z{
		Score:  score,
		Member: member,
	}).Result()

	if err != nil {
		return fmt.Errorf("failed to enqueue task: %w", err)
	}

	metrics.QueueOps.WithLabelValues("enqueue", fmt.Sprintf("%d", priority)).Inc()

	q.logger.Debug("task enqueued",
		zap.Int64("task_id", task.ID),
		zap.String("queue", queueKey),
		zap.Time("next_run", task.NextRunTime))

	return nil
}

// Dequeue retrieves and removes a high-priority task from the queue
// It checks all priority queues from highest to lowest
func (q *TaskQueue) Dequeue(ctx context.Context, timeout time.Duration) (*Task, error) {
	// Try each priority queue from highest to lowest
	for priority := 0; priority <= 3; priority++ {
		queueKey := fmt.Sprintf("hive:task:queue:p%d", priority)

		// Get the highest priority task (lowest score = earliest time)
		result, err := q.redis.ZPopMin(ctx, queueKey, 1).Result()
		if err != nil {
			if err == redis.Nil {
				continue // Try next priority queue
			}
			return nil, fmt.Errorf("failed to dequeue from %s: %w", queueKey, err)
		}

		if len(result) == 0 {
			continue
		}

		// Parse the member to extract task data
		member := result[0].Member.(string)
		task, err := q.parseTaskMember(member)
		if err != nil {
			q.logger.Error("failed to parse task from queue", zap.String("member", member), zap.Error(err))
			continue // Skip invalid entries
		}

		q.logger.Debug("task dequeued",
			zap.Int64("task_id", task.ID),
			zap.String("queue", queueKey))

		metrics.QueueOps.WithLabelValues("dequeue", fmt.Sprintf("%d", priority)).Inc()

		return task, nil
	}

	// No tasks available, wait with blocking using BZPopMin
	// BZPopMin blocks until timeout and returns the min element from the first non-empty sorted set
	result, err := q.redis.BZPopMin(ctx, timeout,
		fmt.Sprintf("hive:task:queue:p0"),
		fmt.Sprintf("hive:task:queue:p1"),
		fmt.Sprintf("hive:task:queue:p2"),
		fmt.Sprintf("hive:task:queue:p3"),
	).Result()
	if err != nil {
		if err == redis.Nil {
			return nil, nil // Timeout, no task available
		}
		return nil, fmt.Errorf("failed to blocking dequeue: %w", err)
	}

	member := result.Member.(string)
	task, err := q.parseTaskMember(member)
	if err != nil {
		return nil, fmt.Errorf("failed to parse task: %w", err)
	}

	metrics.QueueOps.WithLabelValues("dequeue", "blocking").Inc()

	return task, nil
}

// parseTaskMember extracts task data from queue member string
// Format: "taskID:jsonData"
func (q *TaskQueue) parseTaskMember(member string) (*Task, error) {
	// Find the first colon that separates task ID from JSON
	colonIdx := -1
	for i, c := range member {
		if c == ':' {
			colonIdx = i
			break
		}
	}

	if colonIdx == -1 {
		return nil, fmt.Errorf("invalid member format: no colon separator")
	}

	jsonData := member[colonIdx+1:]
	var task Task
	if err := json.Unmarshal([]byte(jsonData), &task); err != nil {
		return nil, fmt.Errorf("failed to unmarshal task: %w", err)
	}

	return &task, nil
}

// Peek returns the highest priority task without removing it
func (q *TaskQueue) Peek(ctx context.Context) (*Task, error) {
	// Check each priority queue
	for priority := 0; priority <= 3; priority++ {
		queueKey := fmt.Sprintf("hive:task:queue:p%d", priority)

		result, err := q.redis.ZRangeWithScores(ctx, queueKey, 0, 0).Result()
		if err != nil {
			continue
		}

		if len(result) == 0 {
			continue
		}

		member := result[0].Member.(string)
		task, err := q.parseTaskMember(member)
		if err != nil {
			continue
		}

		return task, nil
	}

	return nil, nil
}

// Size returns the total number of tasks in all priority queues
// and refreshes the queue length gauge for Prometheus.
func (q *TaskQueue) Size(ctx context.Context) (map[int]int64, error) {
	sizes := make(map[int]int64)

	for priority := 0; priority <= 3; priority++ {
		queueKey := fmt.Sprintf("hive:task:queue:p%d", priority)
		size, err := q.redis.ZCard(ctx, queueKey).Result()
		if err != nil {
			return nil, err
		}
		sizes[priority] = size
		metrics.QueueLength.WithLabelValues(fmt.Sprintf("%d", priority)).Set(float64(size))
	}

	return sizes, nil
}

// Remove removes a task from the queue
func (q *TaskQueue) Remove(ctx context.Context, task *Task, priority int) error {
	queueKey := fmt.Sprintf("hive:task:queue:p%d", priority)

	// We need to find and remove by matching task ID
	data, err := json.Marshal(task)
	if err != nil {
		return err
	}

	member := fmt.Sprintf("%d:%s", task.ID, data)
	_, err = q.redis.ZRem(ctx, queueKey, member).Result()
	return err
}

// Clear removes all tasks from all priority queues
func (q *TaskQueue) Clear(ctx context.Context) error {
	for priority := 0; priority <= 3; priority++ {
		queueKey := fmt.Sprintf("hive:task:queue:p%d", priority)
		if err := q.redis.Del(ctx, queueKey).Err(); err != nil {
			return err
		}
	}
	return nil
}
