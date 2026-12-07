CREATE TABLE feedback (
 id TEXT PRIMARY KEY NOT NULL,
 project_id TEXT NOT NULL REFERENCES projects(id),
 source_key TEXT NOT NULL,
 command_id TEXT NOT NULL,
 record_json TEXT NOT NULL,
 UNIQUE(project_id,source_key,command_id)
);
