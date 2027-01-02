package api

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/fonu/fonu/internal/auth"
	"github.com/fonu/fonu/internal/notify"
)

type AuthHandler struct {
	auth   *auth.Service
	notify *notify.Service
}

func NewAuthHandler(authSvc *auth.Service, notifySvc *notify.Service) *AuthHandler {
	return &AuthHandler{auth: authSvc, notify: notifySvc}
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type authStatusResponse struct {
	Initialized   bool    `json:"initialized"`
	Authenticated bool    `json:"authenticated"`
	Username      *string `json:"username,omitempty"`
}

func (h *AuthHandler) Status(w http.ResponseWriter, r *http.Request) {
	initialized, err := h.auth.IsInitialized(r.Context())
	if err != nil {
		writeError(r, w, http.StatusInternalServerError, "读取初始化状态失败")
		return
	}
	authenticated := false
	var username *string
	if sessionID := sessionIDFromContext(r.Context()); sessionID != "" {
		if err := h.auth.ValidateSession(r.Context(), sessionID); err == nil {
			authenticated = true
			if adminID, err := h.auth.AdminIDForSession(r.Context(), sessionID); err == nil {
				if name, err := h.auth.Username(r.Context(), adminID); err == nil {
					username = &name
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, authStatusResponse{
		Initialized:   initialized,
		Authenticated: authenticated,
		Username:      username,
	})
}

func (h *AuthHandler) Setup(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r, w, http.StatusBadRequest, "请求格式无效")
		return
	}
	if err := h.auth.Setup(r.Context(), req.Username, req.Password); err != nil {
		writeError(r, w, http.StatusBadRequest, err.Error())
		return
	}
	sessionID, err := h.auth.Login(r.Context(), req.Username, req.Password)
	if err != nil {
		writeError(r, w, http.StatusInternalServerError, "管理员已创建，请重新登录")
		return
	}
	setSessionCookie(w, r, sessionID)
	writeJSON(w, http.StatusOK, map[string]string{"message": "管理员已创建"})
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r, w, http.StatusBadRequest, "请求格式无效")
		return
	}
	sessionID, err := h.auth.Login(r.Context(), req.Username, req.Password)
	if err != nil {
		if errors.Is(err, auth.ErrUnauthorized) {
			if h.notify != nil {
				h.notify.RecordLoginFailure(r.Context(), clientIP(r))
			}
			writeError(r, w, http.StatusUnauthorized, "用户名或密码错误")
			return
		}
		writeError(r, w, http.StatusInternalServerError, "登录失败")
		return
	}
	setSessionCookie(w, r, sessionID)
	writeJSON(w, http.StatusOK, map[string]string{"message": "登录成功"})
}

func (h *AuthHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OldPassword string `json:"old_password"`
		NewPassword string `json:"new_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r, w, http.StatusBadRequest, "请求格式无效")
		return
	}
	sessionID := sessionIDFromContext(r.Context())
	adminID, err := h.auth.AdminIDForSession(r.Context(), sessionID)
	if err != nil {
		writeError(r, w, http.StatusUnauthorized, "未登录或会话已过期")
		return
	}
	if err := h.auth.ChangePassword(r.Context(), adminID, req.OldPassword, req.NewPassword); err != nil {
		writeError(r, w, http.StatusBadRequest, err.Error())
		return
	}
	clearSessionCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]string{"message": "密码已更新，请重新登录"})
}

func (h *AuthHandler) ChangeUsername(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password    string `json:"password"`
		NewUsername string `json:"new_username"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r, w, http.StatusBadRequest, "请求格式无效")
		return
	}
	sessionID := sessionIDFromContext(r.Context())
	adminID, err := h.auth.AdminIDForSession(r.Context(), sessionID)
	if err != nil {
		writeError(r, w, http.StatusUnauthorized, "未登录或会话已过期")
		return
	}
	if err := h.auth.ChangeUsername(r.Context(), adminID, req.Password, req.NewUsername); err != nil {
		writeError(r, w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "用户名已更新"})
}

func (h *AuthHandler) UpdateAccount(w http.ResponseWriter, r *http.Request) {
 var req struct {
  CurrentPassword string `json:"current_password"`
  NewUsername string `json:"new_username"`
  NewPassword string `json:"new_password"`
 }
 r.Body = http.MaxBytesReader(w, r.Body, 16384)
 if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
  writeError(r, w, http.StatusBadRequest, "请求格式无效")
  return
 }
 adminID, err := h.auth.AdminIDForSession(r.Context(), sessionIDFromContext(r.Context()))
 if err != nil {
  writeError(r, w, http.StatusUnauthorized, "未登录或会话已过期")
  return
 }
 username, relogin, err := h.auth.UpdateAccount(r.Context(), adminID, req.CurrentPassword, req.NewUsername, req.NewPassword)
 if err != nil {
  writeError(r, w, http.StatusBadRequest, err.Error())
  return
 }
 if relogin { clearSessionCookie(w, r) }
 writeJSON(w, http.StatusOK, struct {
  Username string `json:"username"`
  Relogin bool `json:"relogin"`
 }{username, relogin})
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if sessionID := sessionIDFromContext(r.Context()); sessionID != "" {
		_ = h.auth.Logout(r.Context(), sessionID)
	}
	clearSessionCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]string{"message": "已退出登录"})
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, sessionID string) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName(r, "fonu_session"),
		Value:    sessionID,
		Path:     cookiePath(r, "/"),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure: r.TLS != nil || desktopHTTPS(r) || os.Getenv("FONU_SECURE_COOKIE") == "true",
		MaxAge:   int((7 * 24 * time.Hour).Seconds()),
	})
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return strings.TrimSpace(r.RemoteAddr)
	}
	return host
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName(r, "fonu_session"),
		Value:    "",
		Path:     cookiePath(r, "/"),
		HttpOnly: true,
		MaxAge:   -1,
	})
}
