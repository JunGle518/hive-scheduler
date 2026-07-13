package gateway

import (
	"github.com/gin-gonic/gin"
	"github.com/hive-scheduler/hive-scheduler/internal/admin"
)

// Services holds all service dependencies
type Services struct {
	AuthHandler      *admin.AuthHandler
	TaskHandler      *admin.TaskHandler
	ExecutorHandler  *admin.ExecutorHandler
	ExecutionHandler *admin.ExecutionHandler
	MetricsHandler   *admin.MetricsHandler
	JWTSecret        string
}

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
		c.JSON(200, gin.H{"status": "ok"})
	})

	// Ready check endpoint (no auth required)
	r.GET("/ready", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ready"})
	})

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
