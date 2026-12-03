CREATE TABLE cert_ssh_hosts (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 name TEXT NOT NULL,
 config_json TEXT NOT NULL,
 tested_at TEXT NOT NULL DEFAULT '',
 test_ok INTEGER NOT NULL DEFAULT 0
);
CREATE TRIGGER cert_ssh_host_delete_guard BEFORE DELETE ON cert_ssh_hosts
WHEN EXISTS(SELECT 1 FROM certificates WHERE CAST(json_extract(CASE WHEN json_valid(export_json) THEN export_json ELSE '{}' END,'$.ssh.host_id') AS INTEGER)=OLD.id)
BEGIN SELECT RAISE(ABORT,'SSH host is referenced'); END;
CREATE TRIGGER cert_ssh_host_insert_guard BEFORE INSERT ON certificates
WHEN COALESCE(CAST(json_extract(CASE WHEN json_valid(NEW.export_json) THEN NEW.export_json ELSE '{}' END,'$.ssh.host_id') AS INTEGER),0)>0
AND NOT EXISTS(SELECT 1 FROM cert_ssh_hosts WHERE id=CAST(json_extract(CASE WHEN json_valid(NEW.export_json) THEN NEW.export_json ELSE '{}' END,'$.ssh.host_id') AS INTEGER))
BEGIN SELECT RAISE(ABORT,'SSH host does not exist'); END;
CREATE TRIGGER cert_ssh_host_update_guard BEFORE UPDATE OF export_json ON certificates
WHEN COALESCE(CAST(json_extract(CASE WHEN json_valid(NEW.export_json) THEN NEW.export_json ELSE '{}' END,'$.ssh.host_id') AS INTEGER),0)>0
AND NOT EXISTS(SELECT 1 FROM cert_ssh_hosts WHERE id=CAST(json_extract(CASE WHEN json_valid(NEW.export_json) THEN NEW.export_json ELSE '{}' END,'$.ssh.host_id') AS INTEGER))
BEGIN SELECT RAISE(ABORT,'SSH host does not exist'); END;
