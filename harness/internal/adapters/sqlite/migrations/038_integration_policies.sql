CREATE TABLE integration_policies (
 project_id TEXT NOT NULL,
 remote_id TEXT NOT NULL,
 revision INTEGER NOT NULL CHECK(revision>0),
 command_id TEXT NOT NULL,
 record_json TEXT NOT NULL,
 PRIMARY KEY(project_id,remote_id,revision),
 UNIQUE(project_id,remote_id,command_id),
 FOREIGN KEY(project_id,remote_id) REFERENCES pr_repositories(project_id,remote_id)
);
