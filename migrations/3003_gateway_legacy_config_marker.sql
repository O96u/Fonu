-- Retain a migration guard, not executable custom proxy configuration.
-- Historical custom rules must never silently lose access/security directives.
ALTER TABLE proxy_rules RENAME COLUMN nginx_mode TO legacy_config_mode;
INSERT INTO settings(key,value)
SELECT 'legacy_global_config_mode',value FROM settings WHERE key='nginx_global_mode'
ON CONFLICT(key) DO NOTHING;
DELETE FROM settings WHERE key='nginx_global_mode';
