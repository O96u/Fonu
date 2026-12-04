ALTER TABLE notification_inbox ADD COLUMN resource TEXT NOT NULL DEFAULT '';
ALTER TABLE notification_inbox ADD COLUMN ip TEXT NOT NULL DEFAULT '';
ALTER TABLE notification_inbox ADD COLUMN count INTEGER NOT NULL DEFAULT 1;
CREATE INDEX IF NOT EXISTS idx_notification_inbox_event_resource ON notification_inbox(event,resource,id);
