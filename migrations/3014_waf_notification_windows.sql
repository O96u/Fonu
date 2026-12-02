CREATE TABLE IF NOT EXISTS notification_waf_window (
 service_id INTEGER PRIMARY KEY,
 due_at INTEGER NOT NULL,
 count INTEGER NOT NULL DEFAULT 0,
 name TEXT NOT NULL,
 ip TEXT NOT NULL,
 reason TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_notification_waf_due ON notification_waf_window(due_at);
