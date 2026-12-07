CREATE TABLE budget_grants (
 run_id TEXT NOT NULL REFERENCES runs(id),
 command_id TEXT NOT NULL,
 version INTEGER NOT NULL,
 record_json TEXT NOT NULL,
 PRIMARY KEY(run_id,command_id),
 UNIQUE(run_id,version)
);
