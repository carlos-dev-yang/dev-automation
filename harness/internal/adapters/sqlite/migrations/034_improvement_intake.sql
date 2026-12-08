ALTER TABLE runs ADD COLUMN improvement_proposal_id TEXT REFERENCES proposals(id);
ALTER TABLE runs ADD COLUMN improvement_json TEXT NOT NULL DEFAULT 'null';
CREATE INDEX runs_improvement_proposal ON runs(improvement_proposal_id);
