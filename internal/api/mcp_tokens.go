package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/time/rate"
)

type mcpGrant struct {
	ReadID   int64 `json:"read_service_id"`
	Approval bool  `json:"approval"`

	ID            string  `json:"id"`
	Name          string  `json:"name"`
	Logs          bool    `json:"logs"`
	WAFServiceIDs []int64 `json:"waf_service_ids,omitempty"`
	WAFServiceID  int64   `json:"waf_service_id"`
	ExpiresAt     int64   `json:"expires_at"` // Unix seconds, 0 for no expiry.
	Digest        string  `json:"digest,omitempty"`
}

func (g mcpGrant) canRead(id int64) bool {
	return id > 0 && (g.ReadID == 0 || id == g.ReadID)
}

func (g mcpGrant) canWrite(id int64) bool {
	return g.canRead(id) && (id == g.WAFServiceID || slices.Contains(g.WAFServiceIDs, id))
}
func (g mcpGrant) defaultTarget(id int64) int64 {
	if id != 0 {
		return id
	}
	if g.WAFServiceID > 0 {
		return g.WAFServiceID
	}
	if len(g.WAFServiceIDs) == 1 {
		return g.WAFServiceIDs[0]
	}
	return g.ReadID
}
func (g mcpGrant) active() bool {
	return g.Digest != "" && (g.ExpiresAt == 0 || time.Now().Unix() < g.ExpiresAt)
}

type mcpTokens struct {
	Tokens []mcpGrant `json:"tokens"`
}

// Read the single-token format until the first admin change. Keeping the
// original settings key prevents a revoked old token resurfacing on downgrade.
func parseMCPTokens(raw string) (mcpTokens, error) {
	cfg := mcpTokens{Tokens: []mcpGrant{}}
	if raw == "" {
		return cfg, nil
	}
	var legacy struct {
		Digest       string
		Logs         bool
		WAFServiceID int64
	}
	if err := json.Unmarshal([]byte(raw), &legacy); err != nil {
		return cfg, err
	}
	if legacy.Digest != "" {
		cfg.Tokens = append(cfg.Tokens, mcpGrant{ID: "legacy", Name: "原有客户端", Digest: legacy.Digest, Logs: legacy.Logs, WAFServiceID: legacy.WAFServiceID})
	} else if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}
func (a *mcpAPI) tokens(ctx context.Context) (mcpTokens, error) {
	raw, e := a.deps.Settings.Get(ctx, mcpKey)
	if e != nil {
		return mcpTokens{}, e
	}
	return parseMCPTokens(raw)
}
func (c mcpTokens) authenticate(tok string) (mcpGrant, error) {
	sum := sha256.Sum256([]byte(tok))
	digest := []byte(hex.EncodeToString(sum[:]))
	for _, g := range c.Tokens {
		if subtle.ConstantTimeCompare([]byte(g.Digest), digest) == 1 && g.active() {
			return g, nil
		}
	}
	return mcpGrant{}, errors.New("invalid token")
}
func (c mcpTokens) valid(g mcpGrant) bool {
	for _, v := range c.Tokens {
		if reflect.DeepEqual(v, g) && v.active() {
			return true
		}
	}
	return false
}
func (a *mcpAPI) allowClient(id string) bool {
	a.previewMu.Lock()
	defer a.previewMu.Unlock()
	lim := a.limits[id]
	if lim == nil {
		lim = rate.NewLimiter(2, 12)
		a.limits[id] = lim
	}
	return lim.Allow()
}

func (a *mcpAPI) settings(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	a.adminMu.Lock()
	defer a.adminMu.Unlock()
	ctx := r.Context()
	c, e := a.tokens(ctx)
	if e != nil {
		writeError(r, w, 500, "MCP 设置读取失败")
		return
	}
	token := ""
	if r.Method == "POST" {
		var in struct {
			ReadID     int64   `json:"read_service_id"`
			Auto       bool    `json:"auto_apply"`
			Action     string  `json:"action"`
			ID         string  `json:"id"`
			Name       string  `json:"name"`
			Logs       bool    `json:"logs"`
			ServiceIDs []int64 `json:"waf_service_ids"`
			ServiceID  int64   `json:"waf_service_id"`
			ExpiresAt  int64   `json:"expires_at"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
		dec.DisallowUnknownFields()
		if dec.Decode(&in) != nil {
			writeError(r, w, 400, "无效请求")
			return
		}
		i := -1
		for n, g := range c.Tokens {
			if g.ID == in.ID {
				i = n
				break
			}
		}
		switch in.Action {
		case "create":
			if in.ID != "" || len(c.Tokens) >= 100 {
				writeError(r, w, 400, "新建令牌不应提供 ID，最多保留 100 把令牌")
				return
			}
			in.ID = rand.Text()
		case "rotate", "revoke":
			if i < 0 {
				writeError(r, w, 404, "令牌不存在，请刷新")
				return
			}
		default:
			writeError(r, w, 400, "无效令牌操作，请刷新页面")
			return
		}
		if in.Action == "revoke" {
			c.Tokens = append(c.Tokens[:i], c.Tokens[i+1:]...)
		} else {
			in.Name = strings.TrimSpace(in.Name)
			if in.Name == "" || utf8.RuneCountInString(in.Name) > 64 || strings.ContainsAny(in.Name, "\r\n") {
				writeError(r, w, 400, "请输入 1–64 字符的客户端名称")
				return
			}
			for j, v := range c.Tokens {
				if i != j && strings.EqualFold(v.Name, in.Name) {
					writeError(r, w, 400, "客户端名称重复")
					return
				}
			}
			if in.ExpiresAt != 0 && (in.ExpiresAt <= time.Now().Unix() || in.ExpiresAt > 253402300799) {
				writeError(r, w, 400, "过期时间必须晚于当前时间")
				return
			}
			if in.ReadID != 0 {
				if in.ReadID < 1 || a.deps.Proxy == nil || in.ServiceID != 0 && in.ServiceID != in.ReadID {
					writeError(r, w, 400, "写入服务必须在读取范围内")
					return
				}
				if _, e := a.deps.Proxy.Get(ctx, in.ReadID); e != nil {
					writeError(r, w, 400, "读取服务不存在")
					return
				}
			}
			if in.ServiceID != 0 {
				if len(in.ServiceIDs) > 0 {
					writeError(r, w, 400, "请勿同时指定两种写入范围")
					return
				}
				in.ServiceIDs = []int64{in.ServiceID}
			}
			for index, id := range in.ServiceIDs {
				if id <= 0 || a.deps.Proxy == nil || slices.Contains(in.ServiceIDs[:index], id) || in.ReadID > 0 && in.ReadID != id {
					writeError(r, w, 400, "写入服务必须唯一且在读取范围内")
					return
				}
				if _, e := a.deps.Proxy.Get(ctx, id); e != nil {
					writeError(r, w, 400, "服务不存在")
					return
				}
			}
			in.ServiceID = 0
			if len(in.ServiceIDs) == 1 {
				in.ServiceID = in.ServiceIDs[0]
			}
			token = "fonu_" + rand.Text() + rand.Text()
			sum := sha256.Sum256([]byte(token))
			g := mcpGrant{ReadID: in.ReadID, WAFServiceIDs: in.ServiceIDs, Approval: len(in.ServiceIDs) > 0 && !in.Auto, ID: in.ID, Name: in.Name, Logs: in.Logs, WAFServiceID: in.ServiceID, ExpiresAt: in.ExpiresAt, Digest: hex.EncodeToString(sum[:])}
			if i < 0 {
				c.Tokens = append(c.Tokens, g)
			} else {
				c.Tokens[i] = g
			}
		}
		raw, err := json.Marshal(c)
		if err != nil || a.deps.Settings.Set(ctx, mcpKey, string(raw)) != nil {
			writeError(r, w, 500, "MCP 设置保存失败")
			return
		}
		a.previewMu.Lock()
		delete(a.pending, in.ID)
		delete(a.limits, in.ID)
		a.previewMu.Unlock()
		a.logger.Info("MCP grant changed", "client_id", in.ID, "action", in.Action, "logs", in.Logs, "waf_service_ids", in.ServiceIDs, "expires_at", in.ExpiresAt, "peer", r.RemoteAddr)
	}
	enabled := false
	for i, g := range c.Tokens {
		enabled = enabled || g.active()
		c.Tokens[i].Digest = ""
	}
	writeJSON(w, 200, row{"enabled": enabled, "tokens": c.Tokens, "token": token, "now": time.Now().Unix()})
}
