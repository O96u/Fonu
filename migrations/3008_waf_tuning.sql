-- Unknown fields remain unknown for old events; labels are human review only.
ALTER TABLE waf_events ADD COLUMN detection_paranoia INTEGER NOT NULL DEFAULT 0;
ALTER TABLE waf_events ADD COLUMN detection_score INTEGER;
ALTER TABLE waf_events ADD COLUMN level_scores TEXT NOT NULL DEFAULT 'null';
ALTER TABLE waf_events ADD COLUMN review TEXT NOT NULL DEFAULT '';
-- Improve historical fallback labels without changing rule IDs, scores or decisions.
UPDATE waf_events SET category=CASE
 WHEN EXISTS(SELECT 1 FROM json_each(rule_ids) WHERE value BETWEEN 911000 AND 911999) THEN 'method_policy'
 WHEN EXISTS(SELECT 1 FROM json_each(rule_ids) WHERE value=920420) THEN 'content_type_policy'
 WHEN EXISTS(SELECT 1 FROM json_each(rule_ids) WHERE value BETWEEN 921000 AND 921999) THEN 'protocol_attack'
 WHEN EXISTS(SELECT 1 FROM json_each(rule_ids) WHERE value BETWEEN 922000 AND 922999) THEN 'multipart'
 WHEN EXISTS(SELECT 1 FROM json_each(rule_ids) WHERE value BETWEEN 930000 AND 930999) THEN 'lfi'
 WHEN EXISTS(SELECT 1 FROM json_each(rule_ids) WHERE value BETWEEN 931000 AND 931999) THEN 'rfi'
 WHEN EXISTS(SELECT 1 FROM json_each(rule_ids) WHERE value BETWEEN 933000 AND 933999) THEN 'php'
 WHEN EXISTS(SELECT 1 FROM json_each(rule_ids) WHERE value BETWEEN 934000 AND 934999) THEN 'generic'
 WHEN EXISTS(SELECT 1 FROM json_each(rule_ids) WHERE value BETWEEN 943000 AND 943999) THEN 'session_fixation'
 WHEN EXISTS(SELECT 1 FROM json_each(rule_ids) WHERE value BETWEEN 944000 AND 944999) THEN 'java'
 WHEN EXISTS(SELECT 1 FROM json_each(rule_ids) WHERE value BETWEEN 100000 AND 199999) THEN 'custom'
 ELSE category END
WHERE category IN ('other','path_traversal','protocol') AND json_valid(rule_ids);
