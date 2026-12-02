-- The visitor attribution pipeline is local-only in v3. Historical CIDR
-- snapshots and database files are not modified.
DELETE FROM settings WHERE key IN ('analytics_geo_mode','analytics_geo_remote_enabled','analytics_geo_remote_url','analytics_geo_remote_fallback');
