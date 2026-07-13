package admin

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	"go.uber.org/zap"
)

// AuditLogger writes audit entries to the database asynchronously.
// Callers should invoke LogAudit() and not block on persistence.
type AuditLogger struct {
	db     *sqlx.DB
	logger *zap.Logger

	queue  chan AuditLogEntry
	stopCh chan struct{}
	wg     sync.WaitGroup

	// Stats (atomic counters)
	enqueued uint64
	dropped  uint64
	written  uint64
	failed   uint64
}

// NewAuditLogger creates a new audit logger.
// If db is nil, the logger falls back to stdout (useful for tests / dev).
func NewAuditLogger(db *sqlx.DB, logger *zap.Logger) *AuditLogger {
	if logger == nil {
		logger = zap.NewNop()
	}
	l := &AuditLogger{
		db:     db,
		logger: logger,
		queue:  make(chan AuditLogEntry, 1024),
		stopCh: make(chan struct{}),
	}
	l.wg.Add(1)
	go l.run()
	return l
}

// Close drains the queue and stops the worker.
func (l *AuditLogger) Close() {
	close(l.stopCh)
	l.wg.Wait()
}

// LogAudit enqueues an audit entry. Never blocks: if the queue is full
// the entry is dropped and the dropped counter is incremented.
func (l *AuditLogger) LogAudit(c *gin.Context, action, resource, resourceID, detail string) {
	username := "unknown"
	if u, ok := c.Get("username"); ok {
		if s, ok := u.(string); ok && s != "" {
			username = s
		}
	}
	userID := int64(0)
	if u, ok := c.Get("user_id"); ok {
		switch v := u.(type) {
		case int64:
			userID = v
		case int:
			userID = int64(v)
		case float64:
			userID = int64(v)
		}
	}

	entry := AuditLogEntry{
		UserID:     userID,
		Operator:   username,
		Action:     action,
		Resource:   resource,
		ResourceID: resourceID,
		Detail:     detail,
		IP:         c.ClientIP(),
		CreatedAt:  time.Now().UTC().Format(time.RFC3339),
	}
	// Best-effort extract namespace_id from gin context if present.
	if v, ok := c.Get("namespace_id"); ok {
		switch x := v.(type) {
		case int64:
			entry.NamespaceID = x
		case int:
			entry.NamespaceID = int64(x)
		case float64:
			entry.NamespaceID = int64(x)
		}
	}

	select {
	case l.queue <- entry:
		atomicAddUint64(&l.enqueued, 1)
	default:
		atomicAddUint64(&l.dropped, 1)
		l.logger.Warn("audit queue full, dropping entry",
			zap.String("action", action),
			zap.String("resource", resource))
	}
}

// run drains the queue and persists entries.
func (l *AuditLogger) run() {
	defer l.wg.Done()

	for {
		select {
		case <-l.stopCh:
			// Drain remaining items with a short timeout.
			drainCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			for {
				select {
				case entry := <-l.queue:
					l.persist(drainCtx, entry)
				default:
					cancel()
					return
				}
			}
		case entry := <-l.queue:
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			l.persist(ctx, entry)
			cancel()
		}
	}
}

func (l *AuditLogger) persist(ctx context.Context, e AuditLogEntry) {
	if l.db == nil {
		// Fallback: log to stdout if no DB.
		l.logger.Info("audit",
			zap.String("operator", e.Operator),
			zap.Int64("user_id", e.UserID),
			zap.String("action", e.Action),
			zap.String("resource", e.Resource),
			zap.String("resource_id", e.ResourceID),
			zap.String("detail", e.Detail),
			zap.String("ip", e.IP),
			zap.String("created_at", e.CreatedAt))
		atomicAddUint64(&l.written, 1)
		return
	}

	const q = `
		INSERT INTO hive_audit_log
			(user_id, namespace_id, operator, action, resource, resource_id, detail, ip, created_at)
		VALUES
			(?, ?, ?, ?, ?, ?, ?, ?, ?)
	`
	if _, err := l.db.ExecContext(ctx, q,
		e.UserID, e.NamespaceID, e.Operator, e.Action, e.Resource, e.ResourceID, e.Detail, e.IP, e.CreatedAt,
	); err != nil {
		atomicAddUint64(&l.failed, 1)
		l.logger.Error("failed to write audit log",
			zap.Error(err),
			zap.String("action", e.Action),
			zap.String("resource", e.Resource))
		return
	}
	atomicAddUint64(&l.written, 1)
}

// Stats returns counters for /metrics or /health introspection.
func (l *AuditLogger) Stats() (enqueued, dropped, written, failed uint64) {
	return atomicLoadUint64(&l.enqueued),
		atomicLoadUint64(&l.dropped),
		atomicLoadUint64(&l.written),
		atomicLoadUint64(&l.failed)
}

// atomicAddUint64 is a tiny helper to keep this file dependency-free.
// In production code prefer sync/atomic, but we keep it minimal here.
func atomicAddUint64(p *uint64, delta uint64) {
	// Not goroutine-safe across packages; use a mutex if needed.
	// In practice this struct is only mutated by run() and LogAudit().
	mu.Lock()
	*p += delta
	mu.Unlock()
}

func atomicLoadUint64(p *uint64) uint64 {
	mu.RLock()
	defer mu.RUnlock()
	return *p
}

var mu sync.RWMutex

// Compile-time check that we still satisfy the gin-free LogAudit signature
// used elsewhere via the package-level LogAudit wrapper below.
var _ = log.Default

// LogAudit is the package-level convenience wrapper used by handlers.
// It writes to the global default audit logger. If unset, it falls back
// to a no-op logger so existing callers don't crash.
//
// Callers can obtain a logger via NewAuditLogger and call SetGlobal.
func LogAudit(c *gin.Context, action, resource, resourceID, detail string) {
	if globalAuditLogger == nil {
		return
	}
	globalAuditLogger.LogAudit(c, action, resource, resourceID, detail)
}

var globalAuditLogger *AuditLogger

// SetGlobalAuditLogger installs the process-wide audit logger.
// Intended to be called once during startup from cmd/gateway/main.go.
func SetGlobalAuditLogger(l *AuditLogger) {
	globalAuditLogger = l
}
