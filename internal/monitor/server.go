package monitor

import (
	"context"
	"fmt"
	"net/http"
	"runtime"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/hive-scheduler/hive-scheduler/internal/scheduler"
	"github.com/hive-scheduler/hive-scheduler/pkg/metrics"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// MetricsCollector 指标采集器
type MetricsCollector struct {
	alertMgr *scheduler.AlertManager
	tracer   *Tracer
}

// NewMetricsCollector 创建指标采集器
func NewMetricsCollector(alertMgr *scheduler.AlertManager) *MetricsCollector {
	return &MetricsCollector{
		alertMgr: alertMgr,
		tracer:   NewTracer(),
	}
}

// MonitorServer 监控服务
type MonitorServer struct {
	metrics  *MetricsCollector
	alertMgr *scheduler.AlertManager
	trace    *Tracer
	server   *http.Server
	port     int
}

// NewMonitorServer 创建监控服务
func NewMonitorServer(alertMgr *scheduler.AlertManager) *MonitorServer {
	return &MonitorServer{
		metrics:  NewMetricsCollector(alertMgr),
		alertMgr: alertMgr,
		trace:    NewTracer(),
	}
}

// WithPort sets the listen port. Default 8083 (legacy) is overridden when set.
func (s *MonitorServer) WithPort(port int) *MonitorServer {
	s.port = port
	return s
}

// Start 启动监控服务
func (s *MonitorServer) Start(ctx context.Context) error {
	// 注册 Gin 路由
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())

	// 健康检查 (/health alias + /healthz for docker/k8s probes)
	r.GET("/health", s.HealthHandler)
	r.GET("/healthz", s.HealthHandler)

	// Prometheus 指标端点
	r.GET("/metrics", s.MetricsHandler())

	// 启动采集goroutine
	go s.collectMetrics()

	// 启动告警检查goroutine
	go s.checkAlerts(ctx)

	port := s.port
	if port == 0 {
		port = 8083 // legacy default
	}
	addr := fmt.Sprintf(":%d", port)
	s.server = &http.Server{
		Addr:    addr,
		Handler: r,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		s.server.Shutdown(shutdownCtx)
	}()

	return s.server.ListenAndServe()
}

// HealthHandler 健康检查处理器
func (s *MonitorServer) HealthHandler(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status": "healthy",
		"time":   time.Now().Format(time.RFC3339),
	})
}

// MetricsHandler Prometheus指标采集端点
func (s *MonitorServer) MetricsHandler() gin.HandlerFunc {
	h := promhttp.Handler()
	return func(c *gin.Context) {
		h.ServeHTTP(c.Writer, c.Request)
	}
}

// collectMetrics 采集指标
func (s *MonitorServer) collectMetrics() {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	// 初始采集
	s.collectGoInfo()
	s.collectSystemMetrics()

	for range ticker.C {
		s.collectGoInfo()
		s.collectSystemMetrics()
	}
}

func (s *MonitorServer) collectGoInfo() {
	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)

	metrics.GoInfo.WithLabelValues(runtime.Version()).Set(1)

	// 更新调度器相关指标
	metrics.SchedulerLeader.Set(0)
	metrics.SchedulerTasksPending.Set(0)
	metrics.ExecutorRegistered.Set(0)
}

func (s *MonitorServer) collectSystemMetrics() {
	// 采集系统级指标
	// 这些指标可以通过访问其他服务的API或直接查询获得
}

// checkAlerts 检查告警规则
func (s *MonitorServer) checkAlerts(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// 周期性检查告警规则
			s.evaluateAlertRules()
		}
	}
}

func (s *MonitorServer) evaluateAlertRules() {
	// 评估告警规则
	// 实际使用时可以从配置中心或数据库加载告警规则
}

// Tracer 链路追踪器
type Tracer struct {
	// spans map[string]*Span
}

// NewTracer 创建链路追踪器
func NewTracer() *Tracer {
	return &Tracer{}
}

// StartSpan 开始一个追踪span
func (t *Tracer) StartSpan(name string) *Span {
	return &Span{
		name:      name,
		startTime: time.Now(),
	}
}

// Span 追踪span
type Span struct {
	name      string
	startTime time.Time
	endTime   time.Time
	tags      map[string]string
}

// SetTag 设置span标签
func (s *Span) SetTag(key, value string) {
	if s.tags == nil {
		s.tags = make(map[string]string)
	}
	s.tags[key] = value
}

// End 结束span
func (s *Span) End() {
	s.endTime = time.Now()
}

// Duration 获取span持续时间
func (s *Span) Duration() time.Duration {
	if s.endTime.IsZero() {
		return 0
	}
	return s.endTime.Sub(s.startTime)
}
