ALTER TABLE effects ADD COLUMN cleanup_try_limit INTEGER NOT NULL DEFAULT 0 CHECK(cleanup_try_limit>=0);
CREATE TABLE cleanup_retries (
 run_id TEXT NOT NULL REFERENCES runs(id),
 command_id TEXT NOT NULL,
 record_json TEXT NOT NULL,
 PRIMARY KEY(run_id,command_id)
);
