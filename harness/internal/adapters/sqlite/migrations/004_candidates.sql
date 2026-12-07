CREATE TABLE artifacts (
 id TEXT PRIMARY KEY NOT NULL, hash TEXT UNIQUE NOT NULL, size INTEGER NOT NULL CHECK(size>=0)
);
CREATE TABLE candidates (
 step_id TEXT PRIMARY KEY NOT NULL REFERENCES steps(id), attempt_id TEXT NOT NULL REFERENCES attempts(id),
 plan_revision INTEGER NOT NULL, generation INTEGER NOT NULL,
 target_json TEXT NOT NULL,manifest_id TEXT NOT NULL REFERENCES artifacts(id),report_id TEXT NOT NULL REFERENCES artifacts(id)
);
