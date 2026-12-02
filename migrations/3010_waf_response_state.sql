ALTER TABLE waf_events ADD COLUMN response_state TEXT NOT NULL DEFAULT '';
ALTER TABLE waf_events ADD COLUMN outbound_score INTEGER;
ALTER TABLE waf_events ADD COLUMN outbound_threshold INTEGER;
