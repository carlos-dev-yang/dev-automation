CREATE TABLE replay_executions (
 id TEXT PRIMARY KEY,
 plan_id TEXT NOT NULL REFERENCES replay_plans(id),
 command_id TEXT NOT NULL,
 parent_run_id TEXT NOT NULL REFERENCES runs(id),
 record_json TEXT NOT NULL,
 UNIQUE(plan_id, command_id)
);
