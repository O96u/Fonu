CREATE TABLE IF NOT EXISTS mcp_waf_changes (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 service_id INTEGER NOT NULL REFERENCES proxy_rules(id) ON DELETE CASCADE,
 at INTEGER NOT NULL,
 client_id TEXT NOT NULL,
 client_name TEXT NOT NULL,
 approved INTEGER NOT NULL,
 rollback_of INTEGER NOT NULL,
 plan TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_mcp_waf_changes ON mcp_waf_changes(service_id,id DESC);
CREATE INDEX IF NOT EXISTS idx_waf_event_request ON waf_events(request_id) WHERE request_id<>'';
