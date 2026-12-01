-- Diagnostic metadata is optional for historical events. Never fabricate scores.
ALTER TABLE waf_events ADD COLUMN inbound_threshold INTEGER NOT NULL DEFAULT 0;
ALTER TABLE waf_events ADD COLUMN threshold_reached INTEGER;
ALTER TABLE waf_events ADD COLUMN would_block INTEGER;
ALTER TABLE waf_events ADD COLUMN effective_mode TEXT NOT NULL DEFAULT '';
ALTER TABLE waf_events ADD COLUMN path TEXT NOT NULL DEFAULT '';
ALTER TABLE waf_events ADD COLUMN request_id TEXT NOT NULL DEFAULT '';
ALTER TABLE waf_events ADD COLUMN matches TEXT NOT NULL DEFAULT '[]';
ALTER TABLE access_events ADD COLUMN request_id TEXT NOT NULL DEFAULT '';
ALTER TABLE access_events ADD COLUMN waf_inspected INTEGER NOT NULL DEFAULT 0;
ALTER TABLE access_events ADD COLUMN waf_hit INTEGER NOT NULL DEFAULT 0;
ALTER TABLE access_events ADD COLUMN waf_threshold_hit INTEGER NOT NULL DEFAULT 0;
ALTER TABLE access_events ADD COLUMN waf_would_block INTEGER NOT NULL DEFAULT 0;
ALTER TABLE access_events ADD COLUMN waf_score_known INTEGER NOT NULL DEFAULT 0;
ALTER TABLE access_events ADD COLUMN waf_service_id INTEGER NOT NULL DEFAULT 0;
CREATE INDEX IF NOT EXISTS idx_access_events_request_id ON access_events(request_id) WHERE request_id<>'';
CREATE INDEX IF NOT EXISTS idx_access_events_waf_inspected ON access_events(ts,waf_service_id) WHERE waf_inspected=1;
