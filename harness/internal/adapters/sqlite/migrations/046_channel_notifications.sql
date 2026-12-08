CREATE TABLE channel_notification_cursors (
 account_id TEXT PRIMARY KEY NOT NULL,
 owner TEXT NOT NULL,
 version INTEGER NOT NULL CHECK(version>0),
 last_sequence INTEGER NOT NULL CHECK(last_sequence>=0)
);
CREATE TABLE channel_notification_heads (
 run_id TEXT PRIMARY KEY NOT NULL REFERENCES runs(id),
 delivery_id TEXT NOT NULL REFERENCES channel_deliveries(id),
 version INTEGER NOT NULL CHECK(version>0)
);
