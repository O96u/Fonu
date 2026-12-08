-- Operational DDNS alert state is independent of security events.
CREATE TABLE IF NOT EXISTS ddns_alert_state (
 task_id INTEGER PRIMARY KEY REFERENCES ddns_configs(id) ON DELETE CASCADE,
 state TEXT NOT NULL DEFAULT '{}'
);
