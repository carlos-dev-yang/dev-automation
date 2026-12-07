ALTER TABLE attempts ADD COLUMN start_outcome TEXT NOT NULL DEFAULT '' CHECK(start_outcome IN ('','started','not_started','unknown'));
ALTER TABLE decisions ADD COLUMN resume_purpose TEXT NOT NULL DEFAULT '';
