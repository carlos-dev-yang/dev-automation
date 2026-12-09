CREATE TABLE planning_revisions (
 run_id TEXT NOT NULL REFERENCES runs(id),
 command_id TEXT NOT NULL,
 revision INTEGER NOT NULL,
 PRIMARY KEY(run_id,command_id),
 UNIQUE(run_id,revision)
);
