-- 0001_initial_schema.down.sql
-- Revert all tables created by the initial schema. Order matters: drop
-- child tables before parents.

DROP TABLE IF EXISTS hive_alert;
DROP TABLE IF EXISTS hive_audit_log;
DROP TABLE IF EXISTS hive_execution_log;
DROP TABLE IF EXISTS hive_task_dependency;
DROP TABLE IF EXISTS hive_dag_node;
DROP TABLE IF EXISTS hive_dag_workflow;
DROP TABLE IF EXISTS hive_executor_node;
DROP TABLE IF EXISTS hive_task;
DROP TABLE IF EXISTS hive_namespace;
