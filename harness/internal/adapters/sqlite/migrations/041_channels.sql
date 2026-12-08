CREATE TABLE channel_bindings (
 binding_key TEXT NOT NULL,
 revision INTEGER NOT NULL CHECK(revision > 0),
 command_id TEXT NOT NULL,
 project_id TEXT NOT NULL REFERENCES projects(id),
 record_json TEXT NOT NULL CHECK(json_valid(record_json)),
 PRIMARY KEY(binding_key,revision),
 UNIQUE(binding_key,command_id)
);
CREATE TABLE channel_intakes (
 message_key TEXT PRIMARY KEY NOT NULL,
 binding_key TEXT NOT NULL,
 binding_revision INTEGER NOT NULL,
 run_id TEXT NOT NULL UNIQUE REFERENCES runs(id),
 record_json TEXT NOT NULL CHECK(json_valid(record_json)),
 FOREIGN KEY(binding_key,binding_revision) REFERENCES channel_bindings(binding_key,revision)
);
