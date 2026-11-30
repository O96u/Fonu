-- Native access log history no longer depends on a continuously written file.
CREATE TABLE IF NOT EXISTS access_events (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 ts TEXT NOT NULL,
 client_ip TEXT NOT NULL,
 status INTEGER NOT NULL,
 line TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_access_events_ts ON access_events(ts,id);
CREATE INDEX IF NOT EXISTS idx_access_events_ip ON access_events(client_ip,id);
CREATE INDEX IF NOT EXISTS idx_access_events_status ON access_events(status,id);
