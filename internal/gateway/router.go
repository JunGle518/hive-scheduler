package gateway

import (
	"context"
	"database/sql"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/hive-scheduler/hive-scheduler/internal/admin"
	"github.com/hive-scheduler/hive-scheduler/pkg/openapi"
)

// PingPinger is satisfied by anything with a PingContext(ctx) error method.
type PingPinger interface {
	PingContext(ctx context.Context) error
}

// Services holds all service dependencies
type Services struct {
	AuthHandler      *admin.AuthHandler
	TaskHandler      *admin.TaskHandler
	ExecutorHandler  *admin.ExecutorHandler
	ExecutionHandler *admin.ExecutionHandler
	MetricsHandler   *admin.MetricsHandler
	JWTSecret        string
	DB               PingPinger // optional; enables /readyz to probe MySQL
	ServiceName      string
	NodeID           string
}

// compile-time check
var _ PingPinger = (*sql.DB)(nil)

// NewRouter creates and configures the Gin router
func NewRouter(svc *Services) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()

	// Global middleware
	r.Use(gin.Recovery())
	r.Use(TracingMiddleware())
	r.Use(LoggingMiddleware())

	// Health check endpoint (no auth required)
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":  "ok",
			"service": svc.ServiceName,
			"node_id": svc.NodeID,
		})
	})

	// Liveness — cheap, always 200 unless the process is deadlocked.
	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":  "ok",
			"service": svc.ServiceName,
			"node_id": svc.NodeID,
		})
	})

	// Readiness — probes MySQL if a connection is wired in.
	r.GET("/readyz", func(c *gin.Context) {
		if svc.DB == nil {
			c.JSON(http.StatusOK, gin.H{"status": "ok", "checks": gin.H{}})
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := svc.DB.PingContext(ctx); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{
				"status": "degraded",
				"checks": gin.H{"mysql": err.Error()},
			})
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"status": "ok",
			"checks": gin.H{"mysql": "ok"},
		})
	})

	// Legacy alias for /healthz (kept for backward compatibility).
	r.GET("/ready", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ready"})
	})

	// OpenAPI 3.0 spec + interactive docs (no auth required; the spec
	// only describes endpoints and does not expose secrets).
	r.GET("/openapi.json", openapi.Handler)
	r.GET("/docs", openapi.DocsHandler)
	r.GET("/docs/*filepath", openapi.DocsHandler)

	// API v1 routes
	v1 := r.Group("/api/v1")
	{
		// Task management routes
		tasks := v1.Group("/tasks")
		{
			if svc != nil && svc.TaskHandler != nil {
				tasks.POST("", svc.TaskHandler.CreateTask)
				tasks.GET("", svc.TaskHandler.ListTasks)
				tasks.GET("/:id", svc.TaskHandler.GetTask)
				tasks.PUT("/:id", svc.TaskHandler.UpdateTask)
				tasks.DELETE("/:id", svc.TaskHandler.DeleteTask)
				tasks.POST("/:id/execute", svc.TaskHandler.ExecuteTask)
				tasks.POST("/:id/pause", svc.TaskHandler.PauseTask)
				tasks.POST("/:id/resume", svc.TaskHandler.ResumeTask)
			}
		}

		// Executor management routes
		executors := v1.Group("/executors")
		{
			if svc != nil && svc.ExecutorHandler != nil {
				executors.GET("", svc.ExecutorHandler.ListExecutors)
				executors.GET("/:id", svc.ExecutorHandler.GetExecutor)
				executors.POST("/:id/offline", svc.ExecutorHandler.OfflineExecutor)
				executors.POST("/:id/online", svc.ExecutorHandler.OnlineExecutor)
			}
		}

		// Execution management routes
		executions := v1.Group("/executions")
		{
			if svc != nil && svc.ExecutionHandler != nil {
				executions.GET("", svc.ExecutionHandler.ListExecutions)
				executions.GET("/:id", svc.ExecutionHandler.GetExecution)
				executions.POST("/:id/kill", svc.ExecutionHandler.KillExecution)
				executions.GET("/:id/logs", svc.ExecutionHandler.GetExecutionLogs)
			}
		}

		// Auth routes (no JWT required)
		auth := v1.Group("/auth")
		{
			if svc != nil && svc.AuthHandler != nil {
				auth.POST("/login", svc.AuthHandler.Login)
				auth.POST("/logout", svc.AuthHandler.Logout)
			}
		}

		// Protected auth routes (JWT required)
		if svc != nil && svc.AuthHandler != nil && svc.JWTSecret != "" {
			authProtected := v1.Group("/auth")
			authProtected.Use(JWTAuthMiddleware(svc.JWTSecret))
			{
				authProtected.GET("/me", svc.AuthHandler.Me)
			}
		}

		// Metrics routes
		metrics := v1.Group("/metrics")
		{
			if svc != nil && svc.MetricsHandler != nil {
				metrics.GET("", svc.MetricsHandler.GetMetrics)
				metrics.GET("/task/:id", svc.MetricsHandler.GetTaskMetrics)
				metrics.GET("/executor/:id", svc.MetricsHandler.GetExecutorMetrics)
			}
		}
	}

	return r
}
