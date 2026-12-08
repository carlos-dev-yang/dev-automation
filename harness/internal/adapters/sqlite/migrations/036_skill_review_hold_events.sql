CREATE INDEX skill_review_events ON events(run_id,kind,sequence) WHERE kind IN ('evolution.finding_reviewed','skill_review.resumed');
