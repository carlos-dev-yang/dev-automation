ALTER TABLE post_run_finalizations ADD COLUMN version INTEGER NOT NULL DEFAULT 1 CHECK(version>0);
ALTER TABLE post_run_finalizations ADD COLUMN next_eligible_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE post_run_finalizations ADD COLUMN completed_at INTEGER NOT NULL DEFAULT 0;
