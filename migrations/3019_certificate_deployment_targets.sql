CREATE TABLE cert_deployment_targets(
 domain TEXT NOT NULL REFERENCES certificates(domain) ON DELETE CASCADE,
 channel TEXT NOT NULL,
 target TEXT NOT NULL,
 generation TEXT NOT NULL,
 ok INTEGER NOT NULL,
 detail TEXT NOT NULL DEFAULT '',
 updated_at TEXT NOT NULL,
 PRIMARY KEY(domain,channel,target)
);
