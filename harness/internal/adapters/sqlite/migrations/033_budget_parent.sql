ALTER TABLE runs ADD COLUMN parent_run_id TEXT REFERENCES runs(id);
CREATE INDEX runs_parent ON runs(parent_run_id);
