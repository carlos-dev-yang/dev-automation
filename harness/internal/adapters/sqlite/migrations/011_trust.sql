ALTER TABLE runs ADD COLUMN trust_sources_json TEXT NOT NULL DEFAULT '[]';
CREATE TABLE trust_activations (
 kind TEXT NOT NULL CHECK(kind IN ('settings','skills')),scope TEXT NOT NULL,generation INTEGER NOT NULL CHECK(generation>0),
 snapshot_id TEXT NOT NULL REFERENCES artifacts(id),actor TEXT NOT NULL,approval_ref TEXT NOT NULL,reason TEXT NOT NULL,created_at INTEGER NOT NULL,
 PRIMARY KEY(kind,scope)
);
CREATE TABLE trust_activation_events (
 kind TEXT NOT NULL,scope TEXT NOT NULL,generation INTEGER NOT NULL,
 snapshot_id TEXT NOT NULL REFERENCES artifacts(id),actor TEXT NOT NULL,approval_ref TEXT NOT NULL,reason TEXT NOT NULL,created_at INTEGER NOT NULL,
 PRIMARY KEY(kind,scope,generation)
);
