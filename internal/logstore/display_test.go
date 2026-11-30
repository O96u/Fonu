package logstore

import "testing"

func TestLocalizeSystemMessage(t *testing.T) {
	raw := map[string]any{
		"msg":    "application started",
		"listen": ":6893",
	}
	entry := localizeSystemEntry(SystemEntry{
		Level:   "INFO",
		Module:  "SYSTEM",
		Message: "application started",
	}, raw)
	if entry.Message != "应用已启动，监听 :6893" {
		t.Fatalf("unexpected message: %q", entry.Message)
	}
	if entry.Module != "系统" {
		t.Fatalf("unexpected module: %q", entry.Module)
	}
}

func TestLocalizeSystemMessageAdminBootstrap(t *testing.T) {
	raw := map[string]any{
		"msg":      "首次启动已创建管理员账户，请使用以下凭据登录，并在「设置」中尽快修改密码",
		"username": "admin",
		"password": "secret",
	}
	entry := localizeSystemEntry(SystemEntry{
		Message: "首次启动已创建管理员账户，请使用以下凭据登录，并在「设置」中尽快修改密码",
		Module:  "SYSTEM",
	}, raw)
	want := "首次启动已创建管理员账户，请使用以下凭据登录，并在「设置」中尽快修改密码（用户名：admin，密码：secret）"
	if entry.Message != want {
		t.Fatalf("unexpected message: %q", entry.Message)
	}
}

func TestLocalizeSystemMessageAPIRejected(t *testing.T) {
	raw := map[string]any{
		"msg":     "request rejected",
		"method":  "POST",
		"path":    "/api/settings/notify/test",
		"status":  400,
		"message": "Telegram Bot Token 未配置",
	}
	entry := localizeSystemEntry(SystemEntry{Message: "request rejected", Module: "API"}, raw)
	if entry.Message != "API 请求被拒绝（POST /api/settings/notify/test，状态 400）：Telegram Bot Token 未配置" {
		t.Fatalf("unexpected message: %q", entry.Message)
	}
	if entry.Module != "API" {
		t.Fatalf("unexpected module: %q", entry.Module)
	}
}

func TestNativeGatewayLogDisplay(t *testing.T) {
	for _, module := range []string{"GATEWAY", "NATIVE_GATEWAY"} {
		if got := localizeSystemModule(module); got != "原生网关" { t.Fatalf("module %s: %s", module, got) }
	}
	events := map[string]string{
		"gateway publication after cert apply failed": "证书申请后",
		"gateway publication after cert import failed": "证书导入后",
		"gateway publication after cert delete failed": "证书删除后",
		"gateway publication after cert renew failed": "证书续签后",
		"gateway publication after cert update failed": "证书更新后",
	}
	for msg, prefix := range events {
		got := localizeSystemMessage(msg, map[string]any{"error":"listen failed"})
		if want := prefix+"原生网关发布失败：listen failed"; got != want { t.Fatalf("got %q want %q", got, want) }
	}
	// Historical logs remain truthful, not relabeled as current gateway events.
	old := localizeSystemEntry(SystemEntry{Module:"NGINX",Message:"nginx reloaded"},nil)
	if old.Module != "历史反代" || old.Message != "nginx reloaded" { t.Fatalf("history altered: %+v",old) }
}
