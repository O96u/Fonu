-- Existing configured installations keep the previous HTTP-only behavior.
-- Fresh installations have no admin yet; their absent setting uses auto.
INSERT INTO settings(key, value)
SELECT 'ddns_network_config', '{"ipv4_method":"http","ipv6_method":"http"}'
WHERE EXISTS (SELECT 1 FROM admins)
ON CONFLICT(key) DO NOTHING;
