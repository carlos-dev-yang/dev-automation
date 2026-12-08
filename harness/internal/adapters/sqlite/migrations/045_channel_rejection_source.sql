ALTER TABLE channel_receptions ADD COLUMN source_message_key TEXT NOT NULL DEFAULT '';
UPDATE channel_receptions SET source_message_key=COALESCE(message_key,'');
CREATE INDEX channel_rejected_source ON channel_receptions(source_message_key) WHERE disposition='rejected';
