package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
)

var (
	// 任务调度指标
	TaskScheduleTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "hive_task_schedule_total",
			Help: "Total number of tasks scheduled",
		},
		[]string{"namespace", "task_type", "trigger_type"},
	)

	TaskScheduleDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "hive_task_schedule_duration_seconds",
			Help:    "Task scheduling duration",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"namespace", "task_type"},
	)

	// 执行器指标
	ExecutorLoad = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "hive_executor_load",
			Help: "Current executor load",
		},
		[]string{"executor_id", "executor_type"},
	)

	ExecutorTaskDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "hive_executor_task_duration_seconds",
			Help:    "Task execution duration",
			Buckets: []float64{.1, .5, 1, 5, 10, 30, 60, 120, 300},
		},
		[]string{"executor_id", "task_type", "status"},
	)

	// 系统指标
	GoInfo = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "hive_go_info",
			Help: "Go runtime info",
		},
		[]string{"version"},
	)

	// 任务执行指标
	TaskExecutionTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "hive_task_execution_total",
			Help: "Total number of task executions",
		},
		[]string{"namespace", "task_type", "status"},
	)

	// 调度器指标
	SchedulerLeader = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "hive_scheduler_leader",
			Help: "Whether this scheduler is leader (1=yes, 0=no)",
		},
	)

	SchedulerTasksPending = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "hive_scheduler_tasks_pending",
			Help: "Number of tasks pending scheduling",
		},
	)

	// 执行器注册指标
	ExecutorRegistered = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "hive_executor_registered",
			Help: "Number of registered executors",
		},
	)

	// 告警指标
	AlertTriggeredTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "hive_alert_triggered_total",
			Help: "Total number of alerts triggered",
		},
		[]string{"alert_name", "severity"},
	)

	// 队列长度(按优先级拆分)
	QueueLength = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "hive_scheduler_queue_length",
			Help: "Number of tasks waiting in each priority queue",
		},
		[]string{"priority"},
	)

	// 任务派发速率(成功 / 失败)
	DispatchTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "hive_scheduler_dispatch_total",
			Help: "Total number of dispatch attempts by outcome (success|failure)",
		},
		[]string{"namespace", "task_type", "outcome"},
	)

	// 派发错误(细分原因)
	DispatchErrors = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "hive_scheduler_dispatch_errors_total",
			Help: "Total number of dispatch errors by reason",
		},
		[]string{"namespace", "task_type", "reason"},
	)

	// 队列 enqueue / dequeue 速率
	QueueOps = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "hive_scheduler_queue_ops_total",
			Help: "Total number of queue operations",
		},
		[]string{"op", "priority"}, // op: enqueue|dequeue
	)
)

func Register() {
	// 注册所有指标到默认registry
	prometheus.MustRegister(TaskScheduleTotal)
	prometheus.MustRegister(TaskScheduleDuration)
	prometheus.MustRegister(ExecutorLoad)
	prometheus.MustRegister(ExecutorTaskDuration)
	prometheus.MustRegister(GoInfo)
	prometheus.MustRegister(TaskExecutionTotal)
	prometheus.MustRegister(SchedulerLeader)
	prometheus.MustRegister(SchedulerTasksPending)
	prometheus.MustRegister(ExecutorRegistered)
	prometheus.MustRegister(AlertTriggeredTotal)
	prometheus.MustRegister(QueueLength)
	prometheus.MustRegister(DispatchTotal)
	prometheus.MustRegister(DispatchErrors)
	prometheus.MustRegister(QueueOps)
}
