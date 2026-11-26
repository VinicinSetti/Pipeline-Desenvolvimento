CREATE TABLE IF NOT EXISTS operations (
 id TEXT PRIMARY KEY, task_id TEXT NOT NULL REFERENCES tasks(id),
 status TEXT NOT NULL, error_message TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL, updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS operations_active ON operations(task_id) WHERE status IN ('QUEUED','RUNNING');
