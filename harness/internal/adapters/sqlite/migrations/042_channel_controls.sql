CREATE TABLE channel_messages (
 message_key TEXT PRIMARY KEY NOT NULL,
 kind TEXT NOT NULL CHECK(kind IN ('goal','control')),
 binding_key TEXT NOT NULL,
 binding_revision INTEGER NOT NULL,
 run_id TEXT NOT NULL REFERENCES runs(id),
 record_json TEXT NOT NULL CHECK(json_valid(record_json)),
 FOREIGN KEY(binding_key,binding_revision) REFERENCES channel_bindings(binding_key,revision)
);
INSERT INTO channel_messages(message_key,kind,binding_key,binding_revision,run_id,record_json)
 SELECT message_key,'goal',binding_key,binding_revision,run_id,record_json FROM channel_intakes;
DROP TABLE channel_intakes;
CREATE INDEX channel_messages_run ON channel_messages(run_id);
