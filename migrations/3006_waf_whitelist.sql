-- Preserve existing action CHECK and historical events. API exposes whitelist as a separate action.
ALTER TABLE waf_events ADD COLUMN whitelisted INTEGER NOT NULL DEFAULT 0 CHECK(whitelisted IN (0,1));
