package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/hive-scheduler/hive-scheduler/internal/scheduler"
	"github.com/hive-scheduler/hive-scheduler/pkg/config"
	"github.com/hive-scheduler/hive-scheduler/pkg/etcd"
	"github.com/hive-scheduler/hive-scheduler/pkg/health"
	"github.com/hive-scheduler/hive-scheduler/pkg/logger"
	"github.com/hive-scheduler/hive-scheduler/pkg/metrics"
	"github.com/hive-scheduler/hive-scheduler/pkg/mysql"
	"github.com/hive-scheduler/hive-scheduler/pkg/redis"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.uber.org/zap"
)

// version is reported on health endpoints. Override via -ldflags at build time:
//
//	go build -ldflags '-X main.version=1.2.3' ./cmd/scheduler
var version = "dev"

func main() {
	configPath := flag.String("config", "configs/scheduler.yaml", "path to config file")
	flag.Parse()

	// Load config
	cfg, err := config.InitConfig(*configPath)
	if err != nil {
		fmt.Printf("Failed to init config: %v\n", err)
		os.Exit(1)
	}

	// Init logger
	if err := logger.InitLogger(cfg.App.Name); err != nil {
		fmt.Printf("Failed to init logger: %v\n", err)
		os.Exit(1)
	}
	defer logger.Sync()

	log := logger.GetLogger()
	log.Info("Starting scheduler", zap.String("name", cfg.App.Name), zap.Int("port", cfg.App.Port))

	// Init Etcd client
	etcdClient, err := etcd.NewClient(cfg.Etcd.Endpoints)
	if err != nil {
		log.Fatal("Failed to create etcd client", zap.Error(err))
	}
	defer etcdClient.Close()
	log.Info("Etcd client initialized")

	// Init Redis client
	redisClient, err := redis.NewClient(cfg.Redis.Addr, cfg.Redis.Password, cfg.Redis.DB)
	if err != nil {
		log.Fatal("Failed to create redis client", zap.Error(err))
	}
	defer redisClient.Close()
	log.Info("Redis client initialized")

	// Init MySQL client
	mysqlClient, err := mysql.NewDB(cfg.MySQL.DSN)
	if err != nil {
		log.Fatal("Failed to create mysql client", zap.Error(err))
	}
	defer mysqlClient.Close()
	log.Info("MySQL client initialized")

	// Create context for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Get node ID (hostname)
	hostname, _ := os.Hostname()

	// Start leader election
	election := scheduler.NewLeaderElection(etcdClient.Client(), "/hive/scheduler/leader", hostname, log)

	// Campaign with a timeout to avoid blocking forever
	campaignCtx, campaignCancel := context.WithTimeout(ctx, 10*time.Second)
	if err := election.Campaign(campaignCtx); err != nil {
		log.Warn("Failed to acquire leadership, will retry", zap.Error(err))
	} else {
		log.Info("Acquired leadership", zap.String("node_id", hostname))
	}
	campaignCancel()

	// Register Prometheus metrics for this scheduler process
	metrics.Register()
	metrics.GoInfo.WithLabelValues(runtime.Version()).Set(1)

	// Create scheduler server
	server := scheduler.NewServer(
		etcdClient.Client(),
		mysqlClient.DB(),
		redisClient.Client(),
		election,
		log,
	)

	// Start scheduler
	if err := server.Start(ctx); err != nil {
		log.Fatal("Failed to start scheduler", zap.Error(err))
	}

	// Setup HTTP server
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(requestLogger(log))

	// Health endpoints — /healthz is liveness (cheap), /readyz is readiness
	// (probes etcd/redis/mysql). K8s probes should target both endpoints.
	hh := health.New(cfg.App.Name, hostname, version)
	hh.Register("etcd", etcdClient)
	hh.Register("redis", redisClient)
	hh.Register("mysql", mysqlClient)
	hh.IsLeader = election.IsLeader
	hh.Uptime = server.Uptime
	hh.MarkReady()
	router.GET("/healthz", hh.Healthz)
	router.GET("/readyz", hh.Readyz)
	// Keep the legacy /health endpoint as an alias for /healthz so existing
	// monitoring integrations keep working.
	router.GET("/health", hh.Healthz)

	// Metrics endpoint
	router.GET("/metrics", gin.WrapH(promhttp.Handler()))

	// API routes
	api := router.Group("/api/v1")
	{
		// Task CRUD
		api.GET("/tasks", server.ListTasks)
		api.POST("/tasks", server.CreateTask)
		api.GET("/tasks/:id", server.GetTask)
		api.PUT("/tasks/:id", server.UpdateTask)
		api.DELETE("/tasks/:id", server.DeleteTask)
		api.POST("/tasks/:id/execute", server.ExecuteTask)

		// Execution records
		api.GET("/executions", server.ListExecutions)
		api.GET("/executions/:id", server.GetExecution)

		// Executor management
		api.GET("/executors", server.ListExecutors)

		// DAG workflows
		api.GET("/dags", server.ListDAGs)
		api.POST("/dags", server.CreateDAG)
		api.GET("/dags/:id", server.GetDAG)
		api.POST("/dags/:id/execute", server.ExecuteDAG)
	}

	// Start HTTP server
	srv := &http.Server{
		Addr:    fmt.Sprintf(":%d", cfg.App.Port),
		Handler: router,
	}

	go func() {
		log.Info("HTTP server starting", zap.Int("port", cfg.App.Port))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal("HTTP server failed", zap.Error(err))
		}
	}()

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Info("Shutting down server...")

	// Phase 1: flip readiness so LB / K8s stops routing new traffic to us.
	hh.MarkNotReady()

	// Phase 2: stop the scheduler (stops pulling new triggers).
	server.Stop()

	// Phase 3: graceful HTTP shutdown with a hard deadline so a stuck
	// request cannot block the process indefinitely.
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("Server forced to shutdown", zap.Error(err))
	}

	log.Info("Server exited")
}

// requestLogger returns a gin middleware for logging requests
func requestLogger(log *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path

		c.Next()

		log.Info("request",
			zap.String("method", c.Request.Method),
			zap.String("path", path),
			zap.Int("status", c.Writer.Status()),
			zap.Duration("latency", time.Since(start)),
			zap.String("client_ip", c.ClientIP()),
		)
	}
}
