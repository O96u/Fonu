-- Convert the historical mainland switch and retired beta-only mode once.
-- Preserve a finer explicit policy, or copy the currently inherited fine policy.
UPDATE proxy_rules
SET security_json = json_set(security_json, '$.region_policy',
  json(CASE
    WHEN json_extract(security_json,'$.region_policy.mode') IN ('allow','deny')
      THEN json_extract(security_json,'$.region_policy')
    WHEN COALESCE(json_extract(security_json,'$.region_policy.mode'),'inherit') IN ('inherit','')
      AND (SELECT json_extract(value,'$.mode') FROM settings WHERE key='global_region_policy_json' AND json_valid(value)) IN ('allow','deny')
      THEN json((SELECT value FROM settings WHERE key='global_region_policy_json'))
    ELSE json('{"mode":"china"}')
  END))
WHERE json_valid(security_json)
  AND (json_extract(security_json,'$.china_only')=1
    OR json_extract(security_json,'$.region_policy.mode')='china_legacy');
UPDATE proxy_rules SET security_json=json_remove(security_json,'$.china_only')
WHERE json_valid(security_json) AND json_type(security_json,'$.china_only') IS NOT NULL;
UPDATE settings SET value=json_set(value,'$.mode','china')
WHERE key='global_region_policy_json' AND json_valid(value) AND json_extract(value,'$.mode')='china_legacy';
DELETE FROM settings WHERE key IN ('china_cidr_update_interval_hours','china_cidr_source_url_v4','china_cidr_source_url_v6','china_cidr_updated_at','china_cidr_count_v4','china_cidr_count_v6','china_cidr_last_error');
