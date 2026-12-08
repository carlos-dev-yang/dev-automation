CREATE TABLE sync_remotes (
 project_id TEXT NOT NULL REFERENCES projects(id),
 remote_id TEXT NOT NULL,
 record_json TEXT NOT NULL,
 PRIMARY KEY(project_id,remote_id)
);
