CREATE TABLE chat_turns (
 id TEXT PRIMARY KEY,
 version INTEGER NOT NULL CHECK(version BETWEEN 1 AND 3),
 record_json TEXT NOT NULL CHECK(json_valid(record_json))
);
