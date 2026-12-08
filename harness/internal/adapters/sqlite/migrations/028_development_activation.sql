CREATE TABLE development_activations (
 run_id TEXT NOT NULL REFERENCES runs(id),
 command_id TEXT NOT NULL,
 previous_revision INTEGER NOT NULL CHECK(previous_revision > 0),
 record_json TEXT NOT NULL,
 PRIMARY KEY(run_id,command_id),
 UNIQUE(run_id,previous_revision)
);
