CREATE TABLE channel_cursors (
 account_id TEXT PRIMARY KEY NOT NULL,
 owner TEXT NOT NULL,
 version INTEGER NOT NULL CHECK(version>0),
 next_offset INTEGER NOT NULL CHECK(next_offset>=0),
 last_update_at INTEGER NOT NULL CHECK(last_update_at>=0)
);
CREATE TABLE channel_receptions (
 account_id TEXT NOT NULL REFERENCES channel_cursors(account_id),
 update_sequence INTEGER NOT NULL CHECK(update_sequence>0),
 owner TEXT NOT NULL,
 update_hash TEXT NOT NULL,
 disposition TEXT NOT NULL CHECK(disposition IN ('accepted','rejected')),
 run_id TEXT REFERENCES runs(id),
 message_key TEXT REFERENCES channel_messages(message_key),
 record_json TEXT NOT NULL CHECK(json_valid(record_json)),
 PRIMARY KEY(account_id,update_sequence),
 CHECK((disposition='accepted' AND run_id IS NOT NULL AND message_key IS NOT NULL) OR (disposition='rejected' AND run_id IS NULL AND message_key IS NULL))
);
