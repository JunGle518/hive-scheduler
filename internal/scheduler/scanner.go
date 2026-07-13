package scheduler

import (
	"context"
	"fmt"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/jmoiron/sqlx"
	"go.etcd.io/etcd/client/v3"
	"go.uber.org/zap"
)

// TaskScanner scans for tasks that need to be scheduled
type TaskScanner struct {
	etcd      *clientv3.Client
	mysql     *sqlx.DB
	redis     *redis.Client
	lockTtl   time.Duration
	scanBatch int
	logger    *zap.Logger
}

// NewTaskScanner creates a new task scanner
func NewTaskScanner(etcd *clientv3.Client, mysql *sqlx.DB, redis *redis.Client, scanBatch int, logger *zap.Logger) *TaskScanner {
	return &TaskScanner{
		etcd:      etcd,
		mysql:     mysql,
		redis:     redis,
		lockTtl:   30 * time.Second,
		scanBatch: scanBatch,
		logger:    logger,
	}
}

// Scan scans for due tasks and enqueues them
func (s *TaskScanner) Scan(ctx context.Context) ([]*Task, error) {
	// Try to acquire distributed lock to prevent duplicate scanning
	lockKey := "/hive/scanner/lock"
	locked, err := s.acquireLock(ctx, lockKey, s.lockTtl)
	if err != nil {
		return nil, fmt.Errorf("failed to acquire scan lock: %w", err)
	}
	if !locked {
		s.logger.Debug("could not acquire scan lock, skipping this scan")
		return nil, nil
	}
	// Use a detached context for lock release so it succeeds even if the
	// caller's ctx is cancelled. 5s timeout is generous for an etcd Delete.
	defer func() {
		relCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := s.releaseLock(relCtx, lockKey); err != nil {
			s.logger.Warn("failed to release scan lock", zap.Error(err))
		}
	}()

	// Fetch due tasks
	tasks, err := s.fetchDueTasks(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch due tasks: %w", err)
	}

	s.logger.Info("scanned tasks", zap.Int("count", len(tasks)))

	// Enqueue tasks
	for _, task := range tasks {
		if err := s.enqueueTask(ctx, task); err != nil {
			s.logger.Error("failed to enqueue task",
				zap.Int64("task_id", task.ID),
				zap.Error(err))
			continue
		}
	}

	return tasks, nil
}

// fetchDueTasks fetches tasks that are due for execution
func (s *TaskScanner) fetchDueTasks(ctx context.Context) ([]*Task, error) {
	now := time.Now()

	query := `
		SELECT id, namespace_id, name, description, task_type, cron_expression,
		       config, timeout, priority, next_run_time, last_run_time,
		       retry_policy, schedule_type, target_labels, max_instances,
		       enabled, status, created_by, created_at, updated_at, version
		FROM hive_task
		WHERE enabled = true
		  AND next_run_time <= ?
		  AND (status = 'NORMAL' OR status = 'PAUSED')
		ORDER BY priority DESC, next_run_time ASC
		LIMIT ?
	`

	var tasks []*Task
	err := s.mysql.SelectContext(ctx, &tasks, query, now, s.scanBatch)
	if err != nil {
		return nil, err
	}

	return tasks, nil
}

// enqueueTask adds a task to the scheduling queue
func (s *TaskScanner) enqueueTask(ctx context.Context, task *Task) error {
	queueKey := fmt.Sprintf("hive:task:queue:p%d", task.Priority)

	// Serialize task to JSON
	data, err := marshalTask(task)
	if err != nil {
		return err
	}

	// Add to Redis sorted set with score = next_run_time timestamp
	score := float64(task.NextRunTime.Unix())
	_, err = s.redis.ZAdd(ctx, queueKey, &redis.Z{
		Score:  score,
		Member: data,
	}).Result()

	if err != nil {
		return fmt.Errorf("failed to enqueue task: %w", err)
	}

	s.logger.Debug("task enqueued",
		zap.Int64("task_id", task.ID),
		zap.String("queue", queueKey),
		zap.Time("next_run", task.NextRunTime))

	return nil
}

// acquireLock tries to acquire a distributed lock using etcd
func (s *TaskScanner) acquireLock(ctx context.Context, key string, ttl time.Duration) (bool, error) {
	// Create a lease for the lock
	grantResp, err := s.etcd.Grant(ctx, int64(ttl.Seconds()))
	if err != nil {
		return false, err
	}

	// Try to put if not exists using etcd transaction
	txnResp, err := s.etcd.Txn(ctx).If(
		clientv3.Compare(clientv3.Version(key), "=", 0),
	).Then(
		clientv3.OpPut(key, fmt.Sprintf("%d", time.Now().UnixNano()), clientv3.WithLease(grantResp.ID)),
	).Commit()

	if err != nil {
		return false, err
	}

	return txnResp.Succeeded, nil
}

// releaseLock releases a distributed lock
func (s *TaskScanner) releaseLock(ctx context.Context, key string) error {
	_, err := s.etcd.Delete(ctx, key)
	return err
}

// UpdateTaskNextRunTime updates the next run time for a task after scheduling
func (s *TaskScanner) UpdateTaskNextRunTime(ctx context.Context, task *Task, parser *CronParser) error {
	if task.CronExpression == "" || task.ScheduleType != "cron" {
		return nil
	}

	cron, err := parser.Parse(task.CronExpression)
	if err != nil {
		return fmt.Errorf("failed to parse cron expression: %w", err)
	}

	nextTime := cron.Next(time.Now())

	query := `UPDATE hive_task SET next_run_time = ?, updated_at = NOW() WHERE id = ?`
	_, err = s.mysql.ExecContext(ctx, query, nextTime, task.ID)
	if err != nil {
		return fmt.Errorf("failed to update next_run_time: %w", err)
	}

	s.logger.Debug("updated task next_run_time",
		zap.Int64("task_id", task.ID),
		zap.Time("next_run", nextTime))

	return nil
}
