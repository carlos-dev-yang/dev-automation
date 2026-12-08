CREATE TABLE findings (
 id TEXT PRIMARY KEY NOT NULL,
 project_id TEXT NOT NULL REFERENCES projects(id),
 source_kind TEXT NOT NULL CHECK(source_kind='feedback'),
 source_id TEXT NOT NULL REFERENCES feedback(id),
 version INTEGER NOT NULL CHECK(version>0),
 record_json TEXT NOT NULL,
 UNIQUE(source_kind,source_id)
);
CREATE TABLE finding_reviews (
 finding_id TEXT NOT NULL REFERENCES findings(id),
 command_id TEXT NOT NULL,
 result_version INTEGER NOT NULL,
 record_json TEXT NOT NULL,
 PRIMARY KEY(finding_id,command_id),
 UNIQUE(finding_id,result_version)
);
CREATE TABLE proposals (
 id TEXT PRIMARY KEY NOT NULL,
 project_id TEXT NOT NULL REFERENCES projects(id),
 command_id TEXT NOT NULL,
 record_json TEXT NOT NULL,
 UNIQUE(project_id,command_id)
);
CREATE TABLE proposal_findings (
 proposal_id TEXT NOT NULL REFERENCES proposals(id),
 finding_id TEXT NOT NULL REFERENCES findings(id),
 finding_version INTEGER NOT NULL CHECK(finding_version>0),
 PRIMARY KEY(proposal_id,finding_id)
);
