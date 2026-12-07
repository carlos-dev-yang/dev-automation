-- Preserve the collector output independently of an authenticated report.
ALTER TABLE attempts ADD COLUMN raw_output_ref TEXT NOT NULL DEFAULT '';
