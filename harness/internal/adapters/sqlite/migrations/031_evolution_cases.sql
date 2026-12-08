CREATE TABLE cases (
 id TEXT PRIMARY KEY NOT NULL,
 project_id TEXT NOT NULL REFERENCES projects(id),
 command_id TEXT NOT NULL,
 finding_id TEXT NOT NULL REFERENCES findings(id),
 finding_version INTEGER NOT NULL CHECK(finding_version>0),
 input_id TEXT NOT NULL REFERENCES artifacts(id),
 record_json TEXT NOT NULL,
 UNIQUE(project_id,command_id)
);
CREATE INDEX cases_by_finding ON cases(finding_id,finding_version,id);
