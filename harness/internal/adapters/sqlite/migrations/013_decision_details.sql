ALTER TABLE decisions ADD COLUMN details_json TEXT NOT NULL DEFAULT '{}';
ALTER TABLE decisions ADD COLUMN progress_ref TEXT NOT NULL DEFAULT '';
UPDATE decisions SET details_json=json_object('question',question,'options',json_array(),'recommendation','','impact','Earlier decision context was not recorded; inspect retained evidence before resuming.');
