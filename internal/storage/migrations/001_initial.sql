CREATE TABLE IF NOT EXISTS projects (
 id TEXT PRIMARY KEY, name TEXT NOT NULL, repository_path TEXT NOT NULL UNIQUE,
 default_branch TEXT NOT NULL, created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS tasks (
 id TEXT PRIMARY KEY, project_id TEXT NOT NULL REFERENCES projects(id),
 title TEXT NOT NULL, description TEXT NOT NULL, status TEXT NOT NULL,
 priority INTEGER NOT NULL, acceptance_criteria TEXT NOT NULL, max_retries INTEGER NOT NULL,
 dispatched INTEGER NOT NULL DEFAULT 0, created_at TEXT NOT NULL, updated_at TEXT NOT NULL, data TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS tasks_queue ON tasks(project_id,status,dispatched,priority DESC,created_at);
CREATE TABLE IF NOT EXISTS task_dependencies (
 task_id TEXT NOT NULL REFERENCES tasks(id), depends_on_task_id TEXT NOT NULL REFERENCES tasks(id),
 PRIMARY KEY(task_id,depends_on_task_id), CHECK(task_id != depends_on_task_id)
);
CREATE INDEX IF NOT EXISTS dependencies_reverse ON task_dependencies(depends_on_task_id);
CREATE TABLE IF NOT EXISTS workers (
 id TEXT PRIMARY KEY, provider TEXT NOT NULL, status TEXT NOT NULL, last_heartbeat TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS executions (
 id TEXT PRIMARY KEY, task_id TEXT NOT NULL REFERENCES tasks(id), worker_id TEXT NOT NULL REFERENCES workers(id),
 status TEXT NOT NULL, attempt INTEGER NOT NULL, base_commit TEXT NOT NULL DEFAULT '',
 branch TEXT NOT NULL DEFAULT '', worktree_path TEXT NOT NULL DEFAULT '', started_at TEXT NOT NULL,
 finished_at TEXT, exit_code INTEGER, error_message TEXT, data TEXT NOT NULL,
 UNIQUE(task_id,attempt)
);
CREATE INDEX IF NOT EXISTS executions_task ON executions(task_id,started_at DESC);
CREATE TABLE IF NOT EXISTS leases (
 task_id TEXT PRIMARY KEY REFERENCES tasks(id), execution_id TEXT NOT NULL UNIQUE REFERENCES executions(id),
 worker_id TEXT NOT NULL UNIQUE REFERENCES workers(id), acquired_at TEXT NOT NULL,
 heartbeat_at TEXT NOT NULL, expires_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS task_reviews (
 id TEXT PRIMARY KEY, task_id TEXT NOT NULL REFERENCES tasks(id), execution_id TEXT NOT NULL REFERENCES executions(id),
 decision TEXT NOT NULL, feedback TEXT NOT NULL, created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS events (
 id INTEGER PRIMARY KEY AUTOINCREMENT, project_id TEXT NOT NULL REFERENCES projects(id),
 task_id TEXT REFERENCES tasks(id), execution_id TEXT REFERENCES executions(id),
 event_type TEXT NOT NULL, payload TEXT NOT NULL, created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS events_task ON events(task_id,id DESC);
