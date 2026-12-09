CREATE TABLE replay_results (
 execution_id TEXT PRIMARY KEY REFERENCES replay_executions(id),
 record_json TEXT NOT NULL
);
