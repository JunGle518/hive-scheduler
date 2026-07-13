package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/hive-scheduler/hive-scheduler/internal/executor"
	"github.com/hive-scheduler/hive-scheduler/pkg/config"
	"github.com/hive-scheduler/hive-scheduler/pkg/etcd"
	"github.com/hive-scheduler/hive-scheduler/pkg/logger"
	"github.com/hive-scheduler/hive-scheduler/pkg/redis"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.uber.org/zap"
)

func main() {
	configPath := flag.String("config", "configs/executor.yaml", "path to config file")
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
	log.Info("Starting executor", zap.String("name", cfg.App.Name), zap.Int("port", cfg.App.Port))

	// Get hostname for executor ID
	hostname, _ := os.Hostname()
	executorID := fmt.Sprintf("exec-%s", hostname)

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

	// Create context for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Create executor server
	server := executor.NewServer(
		executorID,
		hostname,
		cfg.App.Port,
		etcdClient.Client(),
		redisClient.Client(),
		log,
	)

	// Start executor
	if err := server.Start(ctx); err != nil {
		log.Fatal("Failed to start executor", zap.Error(err))
	}

	// Setup HTTP server
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(requestLogger(log))

	// Health check
	router.GET("/health", func(c *gin.Context) {
		stats := server.Stats()
		c.JSON(http.StatusOK, gin.H{
			"status":      "ok",
			"service":     cfg.App.Name,
			"executor_id": executorID,
			"hostname":    hostname,
			"tasks":       stats.RunningTasks,
			"load":        stats.Load,
			"uptime":      stats.Uptime.String(),
		})
	})

	// Metrics endpoint
	router.GET("/metrics", gin.WrapH(promhttp.Handler()))

	// Task execution endpoints
	router.POST("/api/v1/task/submit", server.SubmitTask)
	router.GET("/api/v1/task/:instance_id/status", server.GetTaskStatus)
	router.POST("/api/v1/task/:instance_id/kill", server.KillTask)

	// Executor registration
	router.POST("/api/v1/executor/register", server.RegisterExecutor)
	router.POST("/api/v1/executor/heartbeat", server.Heartbeat)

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

	log.Info("Shutting down executor...")

	// Stop executor first
	server.Stop()

	// Shutdown HTTP server
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("Server forced to shutdown", zap.Error(err))
	}

	log.Info("Executor exited")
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
