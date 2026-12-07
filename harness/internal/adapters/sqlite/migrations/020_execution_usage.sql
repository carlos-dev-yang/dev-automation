-- Provider totals are immutable with collected Attempt evidence, not worker claims.
-- Existing Attempts remain unknown; historical missing usage is never backfilled as zero.
ALTER TABLE attempts ADD COLUMN usage_json TEXT NOT NULL DEFAULT '{}';
