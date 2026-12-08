CREATE INDEX findings_skill_review ON findings (
 json_extract(record_json,'$.source.run_id'),
 json_extract(record_json,'$.status'),
 json_extract(record_json,'$.confirmed_cause'),
 id
);
