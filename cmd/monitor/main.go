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

	"github.com/hive-scheduler/hive-scheduler/internal/admin"
	"github.com/hive-scheduler/hive-scheduler/internal/monitor"
	"github.com/hive-scheduler/hive-scheduler/internal/scheduler"
	"github.com/hive-scheduler/hive-scheduler/pkg/config"
	"github.com/hive-scheduler/hive-scheduler/pkg/logger"
	"github.com/hive-scheduler/hive-scheduler/pkg/metrics"
	"go.uber.org/zap"
)

var (
	configPath = flag.String("config", "configs/monitor.yaml", "config file path")
)

func main() {
	flag.Parse()

	// 初始化日志
	if err := logger.InitLogger("monitor"); err != nil {
		fmt.Printf("failed to init logger: %v\n", err)
		os.Exit(1)
	}
	defer logger.Sync()

	// 加载配置
	cfg, err := config.InitConfig(*configPath)
	if err != nil {
		logger.Error("failed to init config", zap.Error(err))
		os.Exit(1)
	}

	logger.Info("starting monitor service",
		zap.String("name", cfg.App.Name),
		zap.Int("port", cfg.App.Port),
	)

	// 初始化Prometheus指标
	metrics.Register()

	// 初始化通知器
	notifierConfig := &admin.NotifierConfig{
		DingTalk: admin.DingTalkConfig{
			Webhook: getEnv("DINGTALK_WEBHOOK", ""),
		},
		WeChat: admin.WeChatConfig{
			Webhook: getEnv("WECHAT_WEBHOOK", ""),
		},
	}
	notifier := admin.NewNotifier(notifierConfig)

	// 初始化告警管理器
	alertMgr := scheduler.NewAlertManager()
	alertMgr.SetNotifier(func(channels []string, msg *scheduler.AlertMessage) {
		adminMsg := &admin.AlertMessage{
			AlertName: msg.AlertName,
			Severity:  msg.Severity,
			StartTime: msg.StartTime,
			Details:   msg.Details,
		}
		_ = notifier.Send(channels, adminMsg)
	})

	// 注册默认告警规则
	registerDefaultAlertRules(alertMgr)

	// 创建监控服务 (use configured port so it aligns with healthcheck + port mapping)
	monitorServer := monitor.NewMonitorServer(alertMgr).WithPort(cfg.App.Port)

	// 创建context
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 启动监控服务
	go func() {
		if err := monitorServer.Start(ctx); err != nil && err != http.ErrServerClosed {
			logger.Error("monitor server error", zap.Error(err))
			cancel()
		}
	}()

	// 等待信号
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	logger.Info("shutting down monitor service")
	cancel()
}

// registerDefaultAlertRules 注册默认告警规则
func registerDefaultAlertRules(alertMgr *scheduler.AlertManager) {
	// 任务执行失败告警
	alertMgr.RegisterRule(&scheduler.AlertRule{
		ID:   "task-failure-rate",
		Name: "任务执行失败告警",
		Condition: scheduler.AlertCondition{
			Metric:   "task_failure_rate",
			Operator: ">",
			Value:    0.1,
			Duration: 5 * time.Minute,
		},
		Severity: scheduler.SeverityCritical,
		Channels: []string{"dingtalk", "email"},
		Template: "任务失败率超过10%，请检查执行器状态",
		Enabled:  true,
		Cooldown: 10 * time.Minute,
	})

	// 执行器负载过高告警
	alertMgr.RegisterRule(&scheduler.AlertRule{
		ID:   "executor-load-high",
		Name: "执行器负载过高",
		Condition: scheduler.AlertCondition{
			Metric:   "executor_load",
			Operator: ">",
			Value:    0.9,
			Duration: 2 * time.Minute,
		},
		Severity: scheduler.SeverityWarning,
		Channels: []string{"dingtalk"},
		Template: "执行器 {{ .ExecutorID }} 负载过高",
		Enabled:  true,
		Cooldown: 5 * time.Minute,
	})

	// 调度延迟告警
	alertMgr.RegisterRule(&scheduler.AlertRule{
		ID:   "schedule-delay",
		Name: "调度延迟告警",
		Condition: scheduler.AlertCondition{
			Metric:   "schedule_delay_ms",
			Operator: ">",
			Value:    1000,
			Duration: 1 * time.Minute,
		},
		Severity: scheduler.SeverityWarning,
		Channels: []string{"wechat"},
		Template: "任务调度延迟超过1秒",
		Enabled:  true,
		Cooldown: 5 * time.Minute,
	})
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
