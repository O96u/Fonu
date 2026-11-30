-- Preserve preferences and delivery history from v2.
INSERT INTO settings(key,value)
SELECT 'notify_on_gateway_publication_failure',value FROM settings WHERE key='notify_on_nginx_reload_failure'
ON CONFLICT(key) DO NOTHING;
DELETE FROM settings WHERE key IN ('notify_on_nginx_reload_failure','notify_on_nginx_error');
UPDATE notify_delivery_history SET event='gateway_publication_failure' WHERE event='nginx_reload_failure';
