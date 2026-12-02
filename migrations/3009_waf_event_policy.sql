-- Preserve the policy actually used at inspection time. Historical events remain unknown.
ALTER TABLE waf_events ADD COLUMN crs_version TEXT NOT NULL DEFAULT '';
ALTER TABLE waf_events ADD COLUMN coraza_version TEXT NOT NULL DEFAULT '';
ALTER TABLE waf_events ADD COLUMN profile_id TEXT NOT NULL DEFAULT '';
ALTER TABLE waf_events ADD COLUMN profile_name TEXT NOT NULL DEFAULT '';
ALTER TABLE waf_events ADD COLUMN policy_revision TEXT NOT NULL DEFAULT '';
ALTER TABLE waf_events ADD COLUMN reason TEXT NOT NULL DEFAULT '';
ALTER TABLE waf_events ADD COLUMN interrupt_rule_id INTEGER NOT NULL DEFAULT 0;
