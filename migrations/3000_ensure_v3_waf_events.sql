-- Ensure event schema exists when upgrading from v2's reserved migration 031.
CREATE TABLE IF NOT EXISTS waf_events (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 at_ms INTEGER NOT NULL,
 service_id INTEGER NOT NULL,
 service TEXT NOT NULL,
 domain TEXT NOT NULL,
 port INTEGER NOT NULL,
 client_ip TEXT NOT NULL,
 method TEXT NOT NULL,
 rule_ids TEXT NOT NULL,
 category TEXT NOT NULL,
 action TEXT NOT NULL CHECK(action IN ('detect','block')),
 score INTEGER NOT NULL,
 paranoia INTEGER NOT NULL,
 duration_ms REAL NOT NULL
);
CREATE INDEX IF NOT EXISTS waf_events_time ON waf_events(at_ms DESC,id DESC);
CREATE INDEX IF NOT EXISTS waf_events_ip ON waf_events(client_ip,at_ms DESC);
