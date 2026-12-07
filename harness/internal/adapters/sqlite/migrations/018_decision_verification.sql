ALTER TABLE decisions ADD COLUMN verification_batch_id TEXT NOT NULL DEFAULT '';
-- Recover only kernel-owned verification decisions. A worker progress_ref is
-- free-form data and must never select a continuation control path.
UPDATE decisions SET verification_batch_id=(
 SELECT e.entity_id FROM events e JOIN evaluation_batches b ON b.id=e.entity_id
 WHERE e.kind='verification.decision' AND e.payload=decisions.id
 AND e.run_id=decisions.run_id AND b.run_id=decisions.run_id AND b.step_id=decisions.step_id
 ORDER BY e.sequence DESC LIMIT 1
) WHERE EXISTS (
 SELECT 1 FROM events e JOIN evaluation_batches b ON b.id=e.entity_id
 WHERE e.kind='verification.decision' AND e.payload=decisions.id
 AND e.run_id=decisions.run_id AND b.run_id=decisions.run_id AND b.step_id=decisions.step_id
);
