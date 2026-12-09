package notify

import (
	"strings"
	"time"
)

func formatFooter(at time.Time) string {
	return "Fonu · " + at.Format("2006-01-02 15:04:05")
}

type eventMeta struct {
	icon     string
	category string
}

type AlertContent struct {
	Event     string
	Subject   string
	PushTitle string
	PlainBody string
	HTMLBody  string
	Category  string
	Icon      string
	Detail    string
	Timestamp time.Time
}

func FormatAlert(event, title, message string) AlertContent {
	return FormatAlertAt(event, title, message, time.Now())
}

func FormatAlertAt(event, title, message string, at time.Time) AlertContent {
	meta := eventMetaFor(event)
	title = strings.TrimSpace(title)
	message = strings.TrimSpace(message)
	pushTitle := strings.TrimSpace(meta.icon + " " + title)
	subject := "[Fonu] " + pushTitle
	footer := formatFooter(at)

	detail := message
	if detail == "" {
		detail = "暂无更多详情"
	}

	status, action := eventGuidance(event)
	body := "类型：" + meta.category + " · " + status + "\n\n" + detail
	if action != "" {body += "\n\n建议：" + action}
	plain := strings.Join([]string{pushTitle, "", body, "", footer}, "\n")
	html := formatTelegramHTML(pushTitle, body, at)

	return AlertContent{
		Event:     event,
		Subject:   subject,
		PushTitle: pushTitle,
		PlainBody: plain,
		HTMLBody:  html,
		Category:  meta.category,
		Icon:      meta.icon,
		Detail:    detail,
		Timestamp: at,
	}
}

// Guidance describes the event, not the delivery outcome.
func eventGuidance(event string) (status, action string) {
	switch event {
	case EventPublicIPChange:return "公网地址变化", "前往动态域名核对当前地址及 DNS 同步状态。"
	case EventWAFBlock:return "WAF 已拒绝请求", "前往 WAF 日志核对规则与误报；不要仅凭一次拒绝认定攻击。"
	case EventWAFBan:return "已临时封禁", "前往 WAF 防护查看封禁状态，必要时解除误封。"
	case EventDDNSIPChange:
		return "已同步", "通常无需操作；如服务仍不可访问，请检查 DNS 解析及入口连通性。"
	case EventDDNSRecovery:
  return "已恢复","当前任务已完成同步检查。"
	case EventDDNSFailure:
		return "需要检查", "前往 DDNS 查看错误详情。DNS 服务商错误请检查凭证及记录；本地状态保存失败请检查系统日志及数据库写入状态。"
	case EventCertExpiry:
		return "到期提醒", "前往证书管理检查到期时间、自动续签及 DNS 凭证。"
	case EventCertRenewSuccess:
		return "续签成功", "确认需要部署的服务已使用新证书。"
	case EventCertRenewFailure:
		return "需要处理", "前往证书管理查看失败原因，检查 DNS 凭证及验证记录。"
	case EventIPFrequentAccess:
        return "流量提醒（非攻击判定）","正常影视播放、后台轮询及共享公网出口也会产生高频访问。请先核对业务流量；只有独立证据表明异常时才考虑限流或封禁。可按实际业务调高访问次数阈值。"
 case EventScan, EventCC:
		return "疑似异常", "前往日志中心的访问日志，按入口及来源 IP 核对流量；确认真实客户端 IP 后，可从访问记录管理黑名单：匹配服务时仅限制该规则，未匹配服务时才提供全局封禁确认。分布式高频访问建议结合限流与 CDN 防护。"
	case EventLoginFailure:
		return "登录异常", "核查登录日志；如非本人操作，请检查账号安全。"
	case EventMaintenanceFailure:return "维护任务失败", "前往系统日志查看任务失败原因。"
	case EventGatewayPublicationFailure:
		return "需要处理", "查看原生网关运行状态和系统日志，确认实际运行配置。"
	case "test":
		return "手动测试", ""
	default:
		return "事件提醒", ""
	}
}

func eventMetaFor(event string) eventMeta {
	switch event {
	case EventPublicIPChange:return eventMeta{"🌐","网络"}
	case EventWAFBlock,EventWAFBan:return eventMeta{"🛡️","WAF"}
	case EventDDNSIPChange:
		return eventMeta{"🌐", "DDNS"}
	case EventDDNSRecovery:
  return eventMeta{"✅","DDNS"}
	case EventDDNSFailure:
		return eventMeta{"⚠️", "DDNS"}
	case EventCertExpiry:
		return eventMeta{"📅", "证书"}
	case EventCertRenewSuccess:
		return eventMeta{"✅", "证书"}
	case EventCertRenewFailure:
		return eventMeta{"❌", "证书"}
	case EventScan,EventCC:
        return eventMeta{"🛡️","安全"}
	case EventIPFrequentAccess:
		return eventMeta{"🛡️", "安全"}
	case EventLoginFailure:
		return eventMeta{"🔐", "安全"}
	case EventMaintenanceFailure:return eventMeta{"⚙️","系统维护"}
	case EventGatewayPublicationFailure:
		return eventMeta{"⚙️", "系统"}
	case "test":
		return eventMeta{"🔔", "系统"}
	default:
		return eventMeta{"📣", "告警"}
	}
}

func formatTelegramHTML(title, detail string, at time.Time) string {
	lines := []string{
		"<b>" + escapeHTML(title) + "</b>",
		"",
		"<pre>" + escapeHTML(detail) + "</pre>",
		"",
		"<i>" + escapeHTML(formatFooter(at)) + "</i>",
	}
	return strings.Join(lines, "\n")
}

func escapeHTML(s string) string {
	replacer := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
	)
	return replacer.Replace(s)
}

func (c AlertContent) webhookPayload() map[string]string {
	return map[string]string{
		"event":     c.Event,
		"category":  c.Category,
		"icon":      c.Icon,
		"title":     strings.TrimPrefix(c.PushTitle, c.Icon+" "),
		"message":   c.Detail,
		"formatted": c.PlainBody,
		"time":      c.Timestamp.UTC().Format(time.RFC3339),
	}
}

func (c AlertContent) barkMessage() string {
	status, action := eventGuidance(c.Event)
	body := []string{"类型：" + c.Category + " · " + status, "", c.Detail}
	if action != "" {body = append(body, "", "建议：" + action)}
	return strings.Join(append(body, "", formatFooter(c.Timestamp)), "\n")
}
