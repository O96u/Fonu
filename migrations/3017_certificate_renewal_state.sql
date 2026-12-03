-- Persist stage completion and retry deadlines with the certificate record.
ALTER TABLE certificates ADD COLUMN renewal_json TEXT NOT NULL DEFAULT '{}';
