CREATE TABLE channel_replies (
 id TEXT PRIMARY KEY NOT NULL,
 account_id TEXT NOT NULL,
 update_sequence INTEGER NOT NULL,
 source_message_key TEXT UNIQUE NOT NULL,
 binding_key TEXT NOT NULL,
 binding_revision INTEGER NOT NULL,
 owner TEXT NOT NULL,
 version INTEGER NOT NULL CHECK(version>0),
 status TEXT NOT NULL CHECK(status IN ('pending','sending','sent','failed','unknown','cancelled')),
 content_hash TEXT NOT NULL,
 record_json TEXT NOT NULL CHECK(json_valid(record_json)),
 FOREIGN KEY(account_id,update_sequence) REFERENCES channel_receptions(account_id,update_sequence),
 FOREIGN KEY(binding_key,binding_revision) REFERENCES channel_bindings(binding_key,revision)
);
CREATE INDEX pending_channel_replies ON channel_replies(owner,account_id,status);
CREATE TABLE channel_reply_history (
 reply_id TEXT NOT NULL REFERENCES channel_replies(id),
 version INTEGER NOT NULL CHECK(version>0),
 record_json TEXT NOT NULL CHECK(json_valid(record_json)),
 PRIMARY KEY(reply_id,version)
);
