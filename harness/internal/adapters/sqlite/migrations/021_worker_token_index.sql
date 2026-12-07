CREATE UNIQUE INDEX attempt_token_identity ON attempts(token_hash) WHERE token_hash != '';
