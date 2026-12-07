ALTER TABLE runs ADD COLUMN cleanup_policy_version TEXT NOT NULL DEFAULT 'local-v1';
CREATE TABLE post_run_finalizations (
 run_id TEXT PRIMARY KEY NOT NULL REFERENCES runs(id), effect_id TEXT UNIQUE NOT NULL REFERENCES effects(id),
 policy_version TEXT NOT NULL,status TEXT NOT NULL CHECK(status IN ('pending','running','blocked','complete')),
 blocker TEXT NOT NULL DEFAULT '',manifest_id TEXT NOT NULL REFERENCES artifacts(id)
);
