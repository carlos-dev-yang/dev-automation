CREATE TABLE pr_repositories (
 project_id TEXT NOT NULL,
 remote_id TEXT NOT NULL,
 record_json TEXT NOT NULL,
 PRIMARY KEY(project_id,remote_id),
 FOREIGN KEY(project_id,remote_id) REFERENCES sync_remotes(project_id,remote_id)
);
CREATE TABLE pr_links (
 run_id TEXT PRIMARY KEY NOT NULL REFERENCES runs(id),
 project_id TEXT NOT NULL,
 remote_id TEXT NOT NULL,
 record_json TEXT NOT NULL,
 FOREIGN KEY(project_id,remote_id) REFERENCES pr_repositories(project_id,remote_id)
);
CREATE TABLE pr_observations (
 sequence INTEGER PRIMARY KEY AUTOINCREMENT,
 run_id TEXT NOT NULL REFERENCES pr_links(run_id),
 command_id TEXT NOT NULL,
 record_json TEXT NOT NULL,
 UNIQUE(run_id,command_id)
);
CREATE INDEX pr_observation_history ON pr_observations(run_id,sequence);
