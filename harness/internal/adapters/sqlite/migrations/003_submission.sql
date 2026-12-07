ALTER TABLE attempts ADD COLUMN handle_json TEXT NOT NULL DEFAULT '{}';
ALTER TABLE attempts ADD COLUMN output_ref TEXT NOT NULL DEFAULT '';
ALTER TABLE attempts ADD COLUMN cleanup_complete INTEGER NOT NULL DEFAULT 0 CHECK(cleanup_complete IN (0,1));
ALTER TABLE attempts ADD COLUMN dirty INTEGER NOT NULL DEFAULT 0 CHECK(dirty IN (0,1));
CREATE TABLE command_receipts (
 attempt_id TEXT NOT NULL REFERENCES attempts(id),command_id TEXT NOT NULL,
 run_id TEXT NOT NULL REFERENCES runs(id),payload_hash TEXT NOT NULL,submission_json TEXT NOT NULL,
 PRIMARY KEY(attempt_id,command_id),UNIQUE(attempt_id)
);
CREATE TABLE decisions (
 id TEXT PRIMARY KEY NOT NULL,run_id TEXT NOT NULL REFERENCES runs(id),step_id TEXT NOT NULL REFERENCES steps(id),
 attempt_id TEXT UNIQUE NOT NULL REFERENCES attempts(id),plan_revision INTEGER NOT NULL,
 question TEXT NOT NULL,answer TEXT NOT NULL DEFAULT '',status TEXT NOT NULL CHECK(status IN ('open','answered','superseded'))
);
