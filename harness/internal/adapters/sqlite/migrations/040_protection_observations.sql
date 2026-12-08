CREATE TABLE protection_observations (
 sequence INTEGER PRIMARY KEY AUTOINCREMENT,
 project_id TEXT NOT NULL,
 remote_id TEXT NOT NULL,
 command_id TEXT NOT NULL,
 record_json TEXT NOT NULL CHECK(json_valid(record_json)),
 UNIQUE(project_id,remote_id,command_id),
 FOREIGN KEY(project_id,remote_id) REFERENCES pr_repositories(project_id,remote_id)
);
