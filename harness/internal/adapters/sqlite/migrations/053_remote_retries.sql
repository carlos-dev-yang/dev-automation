CREATE TABLE remote_retries (
 run_id TEXT NOT NULL REFERENCES runs(id),
 kind TEXT NOT NULL,
 command_id TEXT NOT NULL,
 effect_id TEXT NOT NULL REFERENCES effects(id),
 attempt INTEGER NOT NULL CHECK(attempt BETWEEN 2 AND 3),
 record_json TEXT NOT NULL,
 PRIMARY KEY(run_id,kind,command_id),
 UNIQUE(run_id,kind,attempt)
);
