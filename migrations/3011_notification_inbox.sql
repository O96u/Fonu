CREATE TABLE IF NOT EXISTS notification_inbox (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 at TEXT NOT NULL,
 event TEXT NOT NULL,
 title TEXT NOT NULL,
 detail TEXT NOT NULL,
 route TEXT NOT NULL,
 read_at TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_notification_inbox_unread ON notification_inbox(read_at,id);
CREATE TABLE IF NOT EXISTS notification_public_ip (
 family INTEGER PRIMARY KEY CHECK(family IN (4,6)),
 address TEXT NOT NULL
);
