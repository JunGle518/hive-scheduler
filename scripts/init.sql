-- ============================================
-- Hive Scheduler Database Initialization Script
-- Version: 1.0
-- ============================================

-- Create database if not exists
CREATE DATABASE IF NOT EXISTS hive_scheduler DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
USE hive_scheduler;

-- ============================================
-- Namespace Table
-- ============================================
CREATE TABLE IF NOT EXISTS hive_namespace (
    id          BIGINT PRIMARY KEY AUTO_INCREMENT,
    code        VARCHAR(64) NOT NULL UNIQUE COMMENT 'Namespace code',
    name        VARCHAR(128) NOT NULL COMMENT 'Name',
    description VARCHAR(512) COMMENT 'Description',
    owner       VARCHAR(64) NOT NULL COMMENT 'Owner',
    quota_tasks  INT DEFAULT 1000 COMMENT 'Task quota',
    quota_exec   INT DEFAULT 10000 COMMENT 'Daily execution quota',
    created_at  DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at  DATETIME DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_code (code),
    INDEX idx_owner (owner)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- ============================================
-- Task Table
-- ============================================
CREATE TABLE IF NOT EXISTS hive_task (
    id              BIGINT PRIMARY KEY AUTO_INCREMENT,
    namespace_id     BIGINT NOT NULL COMMENT 'Namespace ID',
    name            VARCHAR(128) NOT NULL COMMENT 'Task name',
    description     VARCHAR(512) COMMENT 'Task description',
    task_type       VARCHAR(32) NOT NULL COMMENT 'Task type: java/shell/http/python/sql/plugin',
    cron_expression VARCHAR(64) COMMENT 'Cron expression (second-level)',
    schedule_type   VARCHAR(16) NOT NULL COMMENT 'Schedule type: cron/interval/once/manual',
    config          JSON NOT NULL COMMENT 'Task configuration',
    target_labels   JSON COMMENT 'Target executor labels',
    retry_policy    JSON COMMENT 'Retry policy',
    timeout         INT DEFAULT 3600 COMMENT 'Timeout in seconds',
    max_instances   INT DEFAULT 1 COMMENT 'Max concurrent instances',
    priority        TINYINT DEFAULT 2 COMMENT 'Priority: 0-P0 1-P1 2-P2 3-P3',
    enabled         BOOLEAN DEFAULT true COMMENT 'Enabled',
    status          VARCHAR(16) DEFAULT 'NORMAL' COMMENT 'Status: NORMAL/PAUSED/STOPPED',
    next_run_time   DATETIME COMMENT 'Next run time',
    last_run_time   DATETIME COMMENT 'Last run time',
    created_by      VARCHAR(64) NOT NULL COMMENT 'Creator',
    created_at      DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at      DATETIME DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    version         INT DEFAULT 1 COMMENT 'Version number',
    INDEX idx_namespace (namespace_id),
    INDEX idx_next_run (next_run_time, enabled, status),
    INDEX idx_status (status),
    INDEX idx_created_by (created_by),
    FOREIGN KEY (namespace_id) REFERENCES hive_namespace(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- ============================================
-- Task Version Table
-- ============================================
CREATE TABLE IF NOT EXISTS hive_task_version (
    id          BIGINT PRIMARY KEY AUTO_INCREMENT,
    task_id     BIGINT NOT NULL,
    version     INT NOT NULL,
    config      JSON NOT NULL COMMENT 'Task configuration snapshot',
    created_by  VARCHAR(64) NOT NULL,
    created_at  DATETIME DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uk_task_version (task_id, version),
    FOREIGN KEY (task_id) REFERENCES hive_task(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- ============================================
-- Task Instance Table
-- ============================================
CREATE TABLE IF NOT EXISTS hive_task_instance (
    id              BIGINT PRIMARY KEY AUTO_INCREMENT,
    task_id         BIGINT NOT NULL COMMENT 'Task ID',
    executor_id     VARCHAR(64) COMMENT 'Executor ID',
    status          VARCHAR(16) NOT NULL COMMENT 'Status: PENDING/RUNNING/SUCCESS/FAILED/TIMEOUT/KILLED',
    trigger_type    VARCHAR(16) NOT NULL COMMENT 'Trigger type: cron/manual/api/dependency',
    trigger_time    DATETIME NOT NULL COMMENT 'Trigger time',
    start_time      DATETIME COMMENT 'Start time',
    end_time        DATETIME COMMENT 'End time',
    execution_time  INT COMMENT 'Execution time in milliseconds',
    result          JSON COMMENT 'Execution result',
    output          LONGTEXT COMMENT 'Execution output',
    error_msg       TEXT COMMENT 'Error message',
    retry_count     INT DEFAULT 0 COMMENT 'Retry count',
    instance_id     VARCHAR(64) UNIQUE COMMENT 'Global unique instance ID',
    created_at      DATETIME DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_task_id (task_id),
    INDEX idx_status (status),
    INDEX idx_trigger_time (trigger_time),
    INDEX idx_executor (executor_id),
    FOREIGN KEY (task_id) REFERENCES hive_task(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- ============================================
-- Executor Table
-- ============================================
CREATE TABLE IF NOT EXISTS hive_executor (
    id              VARCHAR(64) PRIMARY KEY,
    name            VARCHAR(128) NOT NULL,
    executor_type   VARCHAR(32) NOT NULL COMMENT 'Executor type',
    labels          JSON COMMENT 'Labels',
    host            VARCHAR(128) NOT NULL,
    port            INT NOT NULL,
    status          VARCHAR(16) DEFAULT 'online' COMMENT 'online/offline/busy',
    current_load    INT DEFAULT 0 COMMENT 'Current load',
    max_load        INT DEFAULT 100 COMMENT 'Max load',
    registered_at   DATETIME DEFAULT CURRENT_TIMESTAMP,
    last_heartbeat  DATETIME,
    INDEX idx_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- ============================================
-- Audit Log Table
-- ============================================
CREATE TABLE IF NOT EXISTS hive_audit_log (
    id          BIGINT PRIMARY KEY AUTO_INCREMENT,
    user_id     BIGINT COMMENT 'User ID',
    namespace_id BIGINT COMMENT 'Namespace ID',
    operator    VARCHAR(64) NOT NULL COMMENT 'Operator',
    action      VARCHAR(32) NOT NULL COMMENT 'Action type',
    resource    VARCHAR(32) NOT NULL COMMENT 'Resource type',
    resource_id VARCHAR(64) COMMENT 'Resource ID',
    detail      JSON COMMENT 'Action details',
    ip          VARCHAR(64) COMMENT 'IP address',
    created_at  DATETIME DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_operator (operator),
    INDEX idx_user (user_id),
    INDEX idx_created_at (created_at),
    INDEX idx_resource (resource, resource_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- ============================================
-- User Table
-- ============================================
CREATE TABLE IF NOT EXISTS hive_user (
    id          BIGINT PRIMARY KEY AUTO_INCREMENT,
    username    VARCHAR(64) NOT NULL UNIQUE,
    password    VARCHAR(256) NOT NULL COMMENT 'bcrypt hash',
    email       VARCHAR(128),
    role        VARCHAR(16) NOT NULL DEFAULT 'viewer' COMMENT 'admin/developer/operator/viewer',
    namespace_ids JSON COMMENT 'Accessible namespaces',
    enabled     BOOLEAN DEFAULT true,
    created_at  DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at  DATETIME DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- ============================================
-- DAG Workflow Table
-- ============================================
CREATE TABLE IF NOT EXISTS hive_dag_workflow (
    id          BIGINT PRIMARY KEY AUTO_INCREMENT,
    namespace_id BIGINT NOT NULL COMMENT 'Namespace ID',
    name        VARCHAR(128) NOT NULL COMMENT 'Workflow name',
    description VARCHAR(512) COMMENT 'Workflow description',
    nodes       JSON NOT NULL COMMENT 'DAG nodes configuration',
    created_by  VARCHAR(64) NOT NULL COMMENT 'Creator',
    status      VARCHAR(16) DEFAULT 'ACTIVE' COMMENT 'Status: ACTIVE/INACTIVE/DELETED',
    created_at  DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at  DATETIME DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_namespace (namespace_id),
    INDEX idx_status (status),
    INDEX idx_created_by (created_by),
    FOREIGN KEY (namespace_id) REFERENCES hive_namespace(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- ============================================
-- DAG Instance Table
-- ============================================
CREATE TABLE IF NOT EXISTS hive_dag_instance (
    id              BIGINT PRIMARY KEY AUTO_INCREMENT,
    workflow_id     BIGINT NOT NULL COMMENT 'Workflow ID',
    instance_id     VARCHAR(64) NOT NULL UNIQUE COMMENT 'Global unique instance ID',
    status          VARCHAR(16) NOT NULL COMMENT 'Status: PENDING/RUNNING/SUCCESS/FAILED',
    node_instances  JSON COMMENT 'Node instance states',
    start_time      DATETIME NOT NULL COMMENT 'Start time',
    end_time        DATETIME COMMENT 'End time',
    created_at      DATETIME DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_workflow (workflow_id),
    INDEX idx_status (status),
    INDEX idx_instance_id (instance_id),
    INDEX idx_trigger_time (start_time),
    FOREIGN KEY (workflow_id) REFERENCES hive_dag_workflow(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- ============================================
-- DAG Node Instance Table (Detailed tracking)
-- ============================================
CREATE TABLE IF NOT EXISTS hive_dag_node_instance (
    id              BIGINT PRIMARY KEY AUTO_INCREMENT,
    dag_instance_id BIGINT NOT NULL COMMENT 'DAG Instance ID',
    node_id         VARCHAR(64) NOT NULL COMMENT 'Node Task ID',
    status          VARCHAR(16) NOT NULL COMMENT 'Status: PENDING/RUNNING/SUCCESS/FAILED/SKIPPED',
    start_time      DATETIME COMMENT 'Start time',
    end_time        DATETIME COMMENT 'End time',
    execution_time  INT COMMENT 'Execution time in milliseconds',
    error_msg       TEXT COMMENT 'Error message',
    output          LONGTEXT COMMENT 'Node execution output',
    retry_count     INT DEFAULT 0 COMMENT 'Retry count',
    executor_id     VARCHAR(64) COMMENT 'Executor ID that ran this node',
    created_at      DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at      DATETIME DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_dag_instance (dag_instance_id),
    INDEX idx_node (node_id),
    INDEX idx_status (status),
    FOREIGN KEY (dag_instance_id) REFERENCES hive_dag_instance(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- ============================================
-- Insert Default Data
-- ============================================

-- Insert default namespace
INSERT INTO hive_namespace (code, name, description, owner) VALUES
('default', 'Default Namespace', 'Default namespace for tasks', 'admin')
ON DUPLICATE KEY UPDATE name = VALUES(name);

-- ============================================
-- Default admin user (DEVELOPMENT ONLY)
-- ============================================
-- ⚠️  DO NOT USE THIS PASSWORD IN PRODUCTION ⚠️
-- Username: admin
-- Password: Hive@2026!
-- After first login, change this password immediately.
--
-- To rotate in production, run:
--   UPDATE hive_user SET password = '<new_bcrypt_hash>' WHERE username = 'admin';
-- Generate a new hash with:
--   python3 -c "import bcrypt; print(bcrypt.hashpw(b'YOUR_NEW_PASSWORD', bcrypt.gensalt(10)).decode())"
-- ============================================
INSERT INTO hive_user (username, password, email, role) VALUES
('admin', '$2a$10$vgkJjPuPONI/l2/D0SBCI.8rJXiec9Nj96NQI00Mp/UaQlMdGeY1K', 'admin@hive-scheduler.com', 'admin')
ON DUPLICATE KEY UPDATE
  role = VALUES(role),
  -- Force password reset on every fresh init.sql run
  password = VALUES(password);

-- ============================================
-- Sample DAG Workflow (for testing)
-- ============================================
INSERT INTO hive_dag_workflow (namespace_id, name, description, nodes, created_by, status) VALUES
(1, 'Sample ETL Pipeline', 'Sample ETL workflow with 3 stages', 
'[
  {
    "task_id": "extract",
    "name": "Extract Data",
    "depends_on": [],
    "config": {"type": "shell", "script": "echo Extract data from source"},
    "timeout": 300,
    "retry_policy": {"max_retries": 2, "retry_interval": 60, "backoff": "exponential"}
  },
  {
    "task_id": "transform",
    "name": "Transform Data",
    "depends_on": ["extract"],
    "config": {"type": "shell", "script": "echo Transform data"},
    "timeout": 600,
    "retry_policy": {"max_retries": 2, "retry_interval": 60, "backoff": "exponential"}
  },
  {
    "task_id": "load",
    "name": "Load Data",
    "depends_on": ["transform"],
    "config": {"type": "shell", "script": "echo Load data to destination"},
    "timeout": 300,
    "retry_policy": {"max_retries": 2, "retry_interval": 60, "backoff": "exponential"}
  }
]',
'admin', 'ACTIVE')
ON DUPLICATE KEY UPDATE name = VALUES(name);
