CREATE TABLE evaluation_batches (
 id TEXT PRIMARY KEY NOT NULL,run_id TEXT NOT NULL REFERENCES runs(id),step_id TEXT NOT NULL REFERENCES steps(id),
 version INTEGER NOT NULL,status TEXT NOT NULL CHECK(status IN ('checks','evaluating','finished')),batch_json TEXT NOT NULL
);
ALTER TABLE attempts ADD COLUMN batch_id TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX evaluation_role ON attempts(batch_id,role) WHERE batch_id<>'';
