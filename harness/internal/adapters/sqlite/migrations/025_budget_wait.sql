CREATE TABLE budget_waits (
 run_id TEXT PRIMARY KEY NOT NULL REFERENCES runs(id),
 record_json TEXT NOT NULL
);
