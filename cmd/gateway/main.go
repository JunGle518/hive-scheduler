package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/gin-gonic/gin"
	_ "github.com/go-sql-driver/mysql"
	"github.com/hive-scheduler/hive-scheduler/internal/admin"
	"github.com/hive-scheduler/hive-scheduler/internal/gateway"
	"github.com/jmoiron/sqlx"
	"github.com/spf13/viper"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

func main() {
	// Parse command line flags
	configPath := flag.String("config", "configs/api.yaml", "path to config file")
	flag.Parse()

	// Initialize logger
	logger := initLogger()
	zap.ReplaceGlobals(logger)
	defer logger.Sync()

	logger.Info("starting gateway service")

	// Load configuration
	if err := loadConfig(*configPath); err != nil {
		logger.Fatal("failed to load config", zap.Error(err))
	}

	// Get configuration values
	appName := viper.GetString("app.name")
	appPort := viper.GetInt("app.port")
	jwtSecret := viper.GetString("jwt.secret")
	rateLimitEnabled := viper.GetBool("rate_limit.enabled")
	rateLimitRPS := viper.GetInt("rate_limit.rps")

	logger.Info("configuration loaded",
		zap.String("app_name", appName),
		zap.Int("app_port", appPort),
		zap.Bool("rate_limit_enabled", rateLimitEnabled),
		zap.Int("rate_limit_rps", rateLimitRPS),
	)

	// Initialize database connection
	db, err := initDB()
	if err != nil {
		logger.Fatal("failed to connect to database", zap.Error(err))
	}
	defer db.Close()

	// Initialize async audit logger and install as global.
	auditLogger := admin.NewAuditLogger(db, logger)
	admin.SetGlobalAuditLogger(auditLogger)
	defer auditLogger.Close()

	// Initialize handlers
	authHandler := admin.NewAuthHandler(db, jwtSecret)
	taskHandler := admin.NewTaskHandler(db)
	executorHandler := admin.NewExecutorHandler(db)
	executionHandler := admin.NewExecutionHandler(db)
	metricsHandler := admin.NewMetricsHandler(db)

	// Create services struct
	svc := &gateway.Services{
		AuthHandler:      authHandler,
		TaskHandler:      taskHandler,
		ExecutorHandler:  executorHandler,
		ExecutionHandler: executionHandler,
		MetricsHandler:   metricsHandler,
		JWTSecret:        jwtSecret,
		DB:               db,
		ServiceName:      appName,
		NodeID:           hostnameOrLocal(),
	}

	// Create router
	router := gateway.NewRouter(svc)

	// Serve Vue.js SPA static files (from web/dist/)
	router.Static("/assets", "web/dist/assets")
	router.StaticFile("/favicon.ico", "web/dist/favicon.ico")
	// SPA fallback: all unmatched routes serve index.html
	router.NoRoute(func(c *gin.Context) {
		c.File("web/dist/index.html")
	})

	if rateLimitEnabled {
		router.Use(gateway.RateLimitMiddleware(rateLimitRPS))
		logger.Info("rate limiting enabled", zap.Int("rps", rateLimitRPS))
	}

	// Setup graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		addr := fmt.Sprintf(":%d", appPort)
		logger.Info("gateway listening", zap.String("address", addr))
		if err := router.Run(addr); err != nil {
			logger.Fatal("failed to start server", zap.Error(err))
		}
	}()

	<-quit
	logger.Info("shutting down gateway")
}

func initLogger() *zap.Logger {
	config := zap.Config{
		Level:       zap.NewAtomicLevelAt(zap.InfoLevel),
		Development: false,
		Encoding:    "json",
		EncoderConfig: zapcore.EncoderConfig{
			TimeKey:        "time",
			LevelKey:       "level",
			NameKey:        "logger",
			CallerKey:      "caller",
			FunctionKey:    zapcore.OmitKey,
			MessageKey:     "msg",
			StacktraceKey:  "stacktrace",
			LineEnding:     zapcore.DefaultLineEnding,
			EncodeLevel:    zapcore.LowercaseLevelEncoder,
			EncodeTime:     zapcore.ISO8601TimeEncoder,
			EncodeDuration: zapcore.SecondsDurationEncoder,
			EncodeCaller:   zapcore.ShortCallerEncoder,
		},
		OutputPaths:      []string{"stdout"},
		ErrorOutputPaths: []string{"stderr"},
	}

	logger, err := config.Build()
	if err != nil {
		panic(fmt.Sprintf("failed to initialize logger: %v", err))
	}
	return logger
}

func loadConfig(path string) error {
	viper.SetConfigFile(path)
	viper.SetConfigType("yaml")

	// Enable environment variable override (e.g. JWT_SECRET, DATABASE_DSN)
	viper.AutomaticEnv()

	if err := viper.ReadInConfig(); err != nil {
		return fmt.Errorf("failed to read config file: %w", err)
	}

	// Expand ${ENV_VAR} references in string values so yaml can
	// reference secrets without committing them.
	expandEnvInViper(viper.GetViper())

	return nil
}

// expandEnvInViper walks all loaded settings and replaces ${VAR} references
// with os.Getenv(VAR). If the env var is unset, the value is left empty.
func expandEnvInViper(v *viper.Viper) {
	for _, key := range v.AllKeys() {
		val := v.Get(key)
		if s, ok := val.(string); ok && strings.Contains(s, "${") {
			v.Set(key, os.ExpandEnv(s))
		}
	}
}

func initDB() (*sqlx.DB, error) {
	dsn := viper.GetString("database.dsn")
	if dsn == "" {
		// Default DSN for development
		dsn = "root:password@tcp(localhost:3306)/hive_scheduler?parseTime=true&loc=Local"
	}

	db, err := sqlx.Connect("mysql", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	// Configure connection pool
	db.SetMaxOpenConns(viper.GetInt("database.max_open_conns"))
	db.SetMaxIdleConns(viper.GetInt("database.max_idle_conns"))

	return db, nil
}

// hostnameOrLocal returns os.Hostname() with a graceful fallback to a
// constant so /healthz never fails because of a hostname error.
func hostnameOrLocal() string {
	if h, err := os.Hostname(); err == nil && h != "" {
		return h
	}
	return "gateway-local"
}
