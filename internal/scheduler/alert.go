package scheduler

import (
	"context"
	"sync"
	"time"
)

// AlertSeverity 告警级别
type AlertSeverity string

const (
	SeverityCritical AlertSeverity = "critical"
	SeverityWarning  AlertSeverity = "warning"
	SeverityInfo     AlertSeverity = "info"
)

// AlertRule 告警规则
type AlertRule struct {
	ID        string
	Name      string
	Condition AlertCondition
	Severity  AlertSeverity
	Channels  []string
	Template  string
	Enabled   bool
	Cooldown  time.Duration
}

// AlertCondition 告警条件
type AlertCondition struct {
	Metric   string
	Operator string
	Value    float64
	Duration time.Duration
}

// AlertMessage 告警消息
type AlertMessage struct {
	AlertName string
	Severity  string
	StartTime time.Time
	Details   map[string]interface{}
}

// NotifyFunc 通知函数类型
type NotifyFunc func(channels []string, msg *AlertMessage)

// AlertManager 告警管理器
type AlertManager struct {
	rules      map[string]*AlertRule
	notifier   NotifyFunc
	mu         sync.RWMutex
	lastAlert  map[string]time.Time
	metricCurr map[string]float64
	metricTime map[string]time.Time
}

// NewAlertManager 创建告警管理器
func NewAlertManager() *AlertManager {
	return &AlertManager{
		rules:      make(map[string]*AlertRule),
		lastAlert:  make(map[string]time.Time),
		metricCurr: make(map[string]float64),
		metricTime: make(map[string]time.Time),
	}
}

// RegisterRule 注册告警规则
func (am *AlertManager) RegisterRule(rule *AlertRule) {
	am.mu.Lock()
	defer am.mu.Unlock()
	am.rules[rule.ID] = rule
}

// GetRule 获取告警规则
func (am *AlertManager) GetRule(id string) *AlertRule {
	am.mu.RLock()
	defer am.mu.RUnlock()
	return am.rules[id]
}

// ListRules 列出所有告警规则
func (am *AlertManager) ListRules() []*AlertRule {
	am.mu.RLock()
	defer am.mu.RUnlock()
	rules := make([]*AlertRule, 0, len(am.rules))
	for _, rule := range am.rules {
		rules = append(rules, rule)
	}
	return rules
}

// Check 检查指标是否触发告警
func (am *AlertManager) Check(ctx context.Context, metric string, value float64) {
	am.mu.Lock()
	am.metricCurr[metric] = value
	am.metricTime[metric] = time.Now()
	am.mu.Unlock()

	am.mu.RLock()
	defer am.mu.RUnlock()

	for _, rule := range am.rules {
		if !rule.Enabled {
			continue
		}
		if rule.Condition.Metric != metric {
			continue
		}

		if am.checkCondition(rule, value) {
			if am.ShouldNotify(rule) {
				am.TriggerAlert(rule, map[string]interface{}{
					"metric": metric,
					"value":  value,
				})
			}
		}
	}
}

// checkCondition 检查条件是否满足
func (am *AlertManager) checkCondition(rule *AlertRule, value float64) bool {
	switch rule.Condition.Operator {
	case ">":
		return value > rule.Condition.Value
	case "<":
		return value < rule.Condition.Value
	case ">=":
		return value >= rule.Condition.Value
	case "<=":
		return value <= rule.Condition.Value
	case "==":
		return value == rule.Condition.Value
	case "!=":
		return value != rule.Condition.Value
	default:
		return false
	}
}

// ShouldNotify 检查是否应该发送通知（冷却期检查）
func (am *AlertManager) ShouldNotify(rule *AlertRule) bool {
	am.mu.RLock()
	defer am.mu.RUnlock()

	lastTime, ok := am.lastAlert[rule.ID]
	if !ok {
		return true
	}

	return time.Since(lastTime) >= rule.Cooldown
}

// TriggerAlert 触发告警
func (am *AlertManager) TriggerAlert(rule *AlertRule, details map[string]interface{}) {
	am.mu.Lock()
	am.lastAlert[rule.ID] = time.Now()
	am.mu.Unlock()

	if am.notifier != nil {
		msg := &AlertMessage{
			AlertName: rule.Name,
			Severity:  string(rule.Severity),
			StartTime: time.Now(),
			Details:   details,
		}
		go func() {
			am.notifier(rule.Channels, msg)
		}()
	}
}

// SetNotifier 设置通知器
func (am *AlertManager) SetNotifier(notifier NotifyFunc) {
	am.notifier = notifier
}
