CREATE TABLE publications (
 id TEXT PRIMARY KEY,
 run_id TEXT NOT NULL REFERENCES runs(id),
 command_id TEXT NOT NULL,
 record_json TEXT NOT NULL,
 UNIQUE(run_id,command_id)
);
