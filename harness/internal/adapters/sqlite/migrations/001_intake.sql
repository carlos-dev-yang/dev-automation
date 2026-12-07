CREATE TABLE runs (
 id TEXT PRIMARY KEY NOT NULL,
 status TEXT NOT NULL CHECK(status IN ('intake','planning','active','waiting','stopping','done','failed','cancelled')),
 version INTEGER NOT NULL CHECK(version > 0),
 plan_revision INTEGER NOT NULL CHECK(plan_revision > 0),
 wait_reason TEXT NOT NULL DEFAULT '',
 cancel_requested INTEGER NOT NULL DEFAULT 0 CHECK(cancel_requested IN (0,1)),
 created_at INTEGER NOT NULL
);
CREATE TABLE intakes (
 run_id TEXT PRIMARY KEY NOT NULL REFERENCES runs(id),
 scope TEXT NOT NULL,
 external_key TEXT NOT NULL,
 input_hash TEXT NOT NULL,
 request_json TEXT NOT NULL,
 UNIQUE(scope,external_key)
);
CREATE TABLE events (
 sequence INTEGER PRIMARY KEY AUTOINCREMENT,
 run_id TEXT NOT NULL REFERENCES runs(id),
 kind TEXT NOT NULL,
 entity_id TEXT NOT NULL,
 payload TEXT NOT NULL,
 created_at INTEGER NOT NULL
);
CREATE INDEX run_events ON events(run_id,sequence);
