CREATE TABLE IF NOT EXISTS notification_outbox (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 event TEXT NOT NULL,
 title TEXT NOT NULL,
 detail TEXT NOT NULL,
 channel TEXT NOT NULL,
 attempts INTEGER NOT NULL DEFAULT 0,
 next_at INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_notification_outbox_due ON notification_outbox(next_at,id);
CREATE TABLE IF NOT EXISTS notification_dedup (
 key TEXT PRIMARY KEY,
 expires_at INTEGER NOT NULL
);
