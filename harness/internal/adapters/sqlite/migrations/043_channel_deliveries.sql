CREATE TABLE channel_deliveries (
 id TEXT PRIMARY KEY NOT NULL,
 run_id TEXT NOT NULL REFERENCES runs(id),
 event_sequence INTEGER NOT NULL REFERENCES events(sequence),
 origin_message_key TEXT NOT NULL REFERENCES channel_messages(message_key),
 binding_key TEXT NOT NULL,
 binding_revision INTEGER NOT NULL,
 version INTEGER NOT NULL CHECK(version>0),
 status TEXT NOT NULL CHECK(status IN ('pending','sending','sent','failed','unknown','cancelled')),
 content_hash TEXT NOT NULL,
 record_json TEXT NOT NULL CHECK(json_valid(record_json)),
 UNIQUE(run_id,event_sequence),
 FOREIGN KEY(binding_key,binding_revision) REFERENCES channel_bindings(binding_key,revision)
);
CREATE TABLE channel_delivery_history (
 delivery_id TEXT NOT NULL REFERENCES channel_deliveries(id),
 version INTEGER NOT NULL CHECK(version>0),
 record_json TEXT NOT NULL CHECK(json_valid(record_json)),
 PRIMARY KEY(delivery_id,version)
);
