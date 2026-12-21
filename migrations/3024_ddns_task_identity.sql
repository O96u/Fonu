-- The legacy index keyed only the first domain across unrelated providers.
-- Full-list conflict checks run transactionally in the DDNS store.
DROP INDEX IF EXISTS idx_ddns_configs_domain_record;
CREATE INDEX IF NOT EXISTS idx_ddns_configs_provider_domain
ON ddns_configs(provider, root_domain, record_name);
