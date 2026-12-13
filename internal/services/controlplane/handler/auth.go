package handler

import (
	"errors"
	"log"
	"math"
	"strconv"
	"strings"
	"time"

	"myaaw/internal/services/controlplane/middleware"
	"myaaw/internal/services/controlplane/service"

	"github.com/gofiber/fiber/v3"
)

func (h *Handler) requestClientMeta(c fiber.Ctx, allowDevice bool) (service.ClientMeta, bool) {
	remoteAddr := c.IP()
	isTLS := false
	if rctx := c.RequestCtx(); rctx != nil {
		if addr := rctx.RemoteAddr(); addr != nil {
			if raw := strings.TrimSpace(addr.String()); raw != "" {
				remoteAddr = raw
			}
		}
		isTLS = rctx.IsTLS()
	}
	tp := h.auth.TrustedProxies()
	ip := tp.ResolveClientIP(remoteAddr, c.Get("X-Forwarded-For"), c.Get("X-Real-IP"))
	isHTTPS := tp.IsHTTPS(remoteAddr, c.Protocol(), c.Get("X-Forwarded-Proto"), isTLS)

	client := service.NormalizeLoginClient(c.Get("X-Myaaw-Client"))
	deviceName := ""
	if allowDevice && client == "desktop" {
		deviceName = c.Get("X-Myaaw-Device")
	}

	return service.ClientMeta{
		Client:     client,
		DeviceName: deviceName,
		UserAgent:  c.Get("User-Agent"),
		IP:         ip,
	}, isHTTPS
}

func setRefreshCookie(c fiber.Ctx, token string, expiresAt, now time.Time, secure bool) {
	maxAge := int(expiresAt.Sub(now).Seconds())
	if maxAge < 0 {
		maxAge = 0
	}
	c.Cookie(&fiber.Cookie{
		Name:     service.RefreshCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		HTTPOnly: true,
		Secure:   secure,
		SameSite: fiber.CookieSameSiteStrictMode,
	})
}

func clearRefreshCookie(c fiber.Ctx, secure bool) {
	c.Cookie(&fiber.Cookie{
		Name:     service.RefreshCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0).UTC(),
		HTTPOnly: true,
		Secure:   secure,
		SameSite: fiber.CookieSameSiteStrictMode,
	})
}

func formatRetryAfter(d time.Duration) string {
	secs := int(math.Ceil(d.Seconds()))
	if secs < 1 {
		secs = 1
	}
	return strconv.Itoa(secs)
}

func toAuthLoginItem(info service.LoginInfo, now time.Time, currentLoginID string, includeDetails bool) AuthLoginItem {
	lastIP, isLocal := service.DisplayIP(info.LastIP)
	var deviceName *string
	if info.DeviceName != "" {
		v := info.DeviceName
		deviceName = &v
	}
	var revokedAt *string
	if info.RevokedAt != nil {
		v := info.RevokedAt.UTC().Format(time.RFC3339)
		revokedAt = &v
	}
	var revokedReason *string
	if info.RevokedReason != "" {
		v := info.RevokedReason
		revokedReason = &v
	}
	item := AuthLoginItem{
		ID:                info.ID,
		Client:            info.Client,
		Browser:           info.Browser,
		OS:                info.OS,
		DeviceName:        deviceName,
		LastIP:            lastIP,
		IsLocal:           isLocal,
		CreatedAt:         info.CreatedAt.UTC().Format(time.RFC3339),
		LastSeenAt:        info.LastSeenAt.UTC().Format(time.RFC3339),
		ExpiresAt:         info.ExpiresAt.UTC().Format(time.RFC3339),
		AbsoluteExpiresAt: info.AbsoluteExpiresAt.UTC().Format(time.RFC3339),
		RevokedAt:         revokedAt,
		RevokedReason:     revokedReason,
		Status:            info.Status(now),
		Current:           currentLoginID != "" && info.ID == currentLoginID,
	}
	if includeDetails {
		createdIP, _ := service.DisplayIP(info.CreatedIP)
		item.CreatedIP = createdIP
		item.UserAgent = info.UserAgent
	}
	return item
}

// Login authenticates the single control-plane user.
// @Summary      Login
// @Description  Authenticate with username and password and receive a bearer access token (and HttpOnly refresh cookie for web/desktop clients).
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        request body LoginRequest true "Credentials"
// @Success      200 {object} LoginResponse
// @Failure      400 {object} common.ErrorResponse
// @Failure      401 {object} common.ErrorResponse
// @Failure      429 {object} common.ErrorResponse
// @Router       /auth/login [post]
func (h *Handler) Login(c fiber.Ctx) error {
	meta, isHTTPS := h.requestClientMeta(c, true)
	if allowed, retryAfter := h.auth.AllowLogin(meta.IP); !allowed {
		c.Set("Retry-After", formatRetryAfter(retryAfter))
		return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
			"error": "too many login attempts, please try again later",
		})
	}

	var req LoginRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "invalid JSON request body",
		})
	}

	pair, err := h.auth.Login(req.Username, req.Password, meta)
	if err != nil {
		if errors.Is(err, service.ErrInvalidCredentials) {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "invalid username or password",
			})
		}
		log.Printf("auth: login failed: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "internal server error",
		})
	}

	if pair.RefreshToken != "" {
		setRefreshCookie(c, pair.RefreshToken, pair.RefreshExpiresAt, h.auth.Now(), isHTTPS)
	}

	return c.JSON(fiber.Map{
		"token":                pair.AccessToken,
		"expires_at":           pair.AccessExpiresAt.UTC().Format(time.RFC3339),
		"user_id":              h.auth.UserID(),
		"role":                 h.auth.Role(),
		"must_change_password": h.auth.MustChangePassword(),
	})
}

// Refresh rotates the HttpOnly refresh cookie and returns a fresh access token.
// @Summary      Refresh access token
// @Description  Rotates the HttpOnly myaaw_refresh cookie and issues a new short-lived access token. Requires X-Myaaw-Client header (web or desktop).
// @Tags         Auth
// @Produce      json
// @Success      200 {object} LoginResponse
// @Failure      401 {object} common.ErrorResponse
// @Failure      403 {object} common.ErrorResponse
// @Failure      429 {object} common.ErrorResponse
// @Router       /auth/refresh [post]
func (h *Handler) Refresh(c fiber.Ctx) error {
	if _, ok := service.ValidateCSRFClientHeader(c.Get("X-Myaaw-Client")); !ok {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "missing or invalid X-Myaaw-Client header",
		})
	}

	meta, isHTTPS := h.requestClientMeta(c, false)
	if allowed, retryAfter := h.auth.AllowRefresh(meta.IP); !allowed {
		c.Set("Retry-After", formatRetryAfter(retryAfter))
		return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
			"error": "too many refresh requests, please try again later",
		})
	}

	rawRefresh := strings.TrimSpace(c.Cookies(service.RefreshCookieName))
	if rawRefresh == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "missing refresh token",
		})
	}

	pair, err := h.auth.Refresh(rawRefresh, meta)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrRefreshInProgress):
			// Grace window: do NOT clear cookie or revoke login.
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "refresh_in_progress",
				"code":  "refresh_in_progress",
			})
		case errors.Is(err, service.ErrTokenReuse), errors.Is(err, service.ErrInvalidToken):
			clearRefreshCookie(c, isHTTPS)
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "invalid or expired refresh token",
			})
		default:
			log.Printf("auth: refresh failed: %v", err)
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "internal server error",
			})
		}
	}

	setRefreshCookie(c, pair.RefreshToken, pair.RefreshExpiresAt, h.auth.Now(), isHTTPS)
	return c.JSON(fiber.Map{
		"token":                pair.AccessToken,
		"expires_at":           pair.AccessExpiresAt.UTC().Format(time.RFC3339),
		"user_id":              h.auth.UserID(),
		"role":                 h.auth.Role(),
		"must_change_password": h.auth.MustChangePassword(),
	})
}

// Me returns the authenticated user.
// @Summary      Current user
// @Description  Returns the control-plane username and the agent user ID that conversation and chat requests default to.
// @Tags         Auth
// @Produce      json
// @Security     BearerAuth
// @Success      200 {object} UsernameResponse
// @Failure      401 {object} common.ErrorResponse
// @Router       /auth/me [get]
func (h *Handler) Me(c fiber.Ctx) error {
	return c.JSON(fiber.Map{
		"username":             h.auth.Username(),
		"user_id":              h.auth.UserID(),
		"role":                 h.auth.Role(),
		"must_change_password": h.auth.MustChangePassword(),
	})
}

// Logout revokes the current login (from refresh cookie and/or bearer token) and clears the cookie.
// @Summary      Logout
// @Description  Revokes the current login even if the access token has expired. Requires X-Myaaw-Client when a refresh cookie is present.
// @Tags         Auth
// @Success      204 "No Content"
// @Failure      403 {object} common.ErrorResponse
// @Router       /auth/logout [post]
func (h *Handler) Logout(c fiber.Ctx) error {
	rawRefresh := strings.TrimSpace(c.Cookies(service.RefreshCookieName))
	if rawRefresh != "" {
		if _, ok := service.ValidateCSRFClientHeader(c.Get("X-Myaaw-Client")); !ok {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
				"error": "missing or invalid X-Myaaw-Client header",
			})
		}
	}

	_, isHTTPS := h.requestClientMeta(c, false)
	accessToken := middleware.BearerToken(c)
	if err := h.auth.Logout(accessToken, rawRefresh); err != nil {
		log.Printf("auth: logout failed: %v", err)
		clearRefreshCookie(c, isHTTPS)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "internal server error",
		})
	}
	clearRefreshCookie(c, isHTTPS)
	return c.SendStatus(fiber.StatusNoContent)
}

// ListLogins returns active or historical logins for the authenticated account.
// @Summary      List logins
// @Tags         Auth
// @Produce      json
// @Security     BearerAuth
// @Param        status query string false "Filter: active, history, or all" default(active)
// @Param        limit query int false "Page size (default 50, max 100)"
// @Param        cursor query string false "Pagination cursor"
// @Success      200 {object} AuthLoginsResponse
// @Failure      400 {object} common.ErrorResponse
// @Failure      401 {object} common.ErrorResponse
// @Router       /auth/logins [get]
func (h *Handler) ListLogins(c fiber.Ctx) error {
	status := c.Query("status", "active")
	limit := 0
	if rawLimit := strings.TrimSpace(c.Query("limit")); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed <= 0 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid limit parameter"})
		}
		limit = parsed
	}
	cursor := c.Query("cursor")

	token := middleware.BearerToken(c)
	accountID := h.auth.AccountIDForAccess(token)
	currentLoginID := h.auth.LoginIDForAccess(token)

	rows, nextCursor, err := h.auth.ListLogins(accountID, status, limit, cursor)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidFilter), errors.Is(err, service.ErrInvalidCursor):
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
		default:
			log.Printf("auth: list logins failed: %v", err)
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
		}
	}

	now := h.auth.Now()
	items := make([]AuthLoginItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, toAuthLoginItem(row, now, currentLoginID, false))
	}
	return c.JSON(AuthLoginsResponse{
		Logins:     items,
		NextCursor: nextCursor,
	})
}

// GetLogin returns detailed metadata for a single login (including created_ip and user_agent).
// @Summary      Get login details
// @Tags         Auth
// @Produce      json
// @Security     BearerAuth
// @Param        id path string true "Login ID"
// @Success      200 {object} AuthLoginItem
// @Failure      401 {object} common.ErrorResponse
// @Failure      404 {object} common.ErrorResponse
// @Router       /auth/logins/{id} [get]
func (h *Handler) GetLogin(c fiber.Ctx) error {
	token := middleware.BearerToken(c)
	accountID := h.auth.AccountIDForAccess(token)
	currentLoginID := h.auth.LoginIDForAccess(token)

	info, err := h.auth.GetLogin(accountID, c.Params("id"))
	if err != nil {
		if errors.Is(err, service.ErrLoginNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "login not found"})
		}
		log.Printf("auth: get login failed: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
	}
	return c.JSON(toAuthLoginItem(info, h.auth.Now(), currentLoginID, true))
}

// LogoutLogin revokes a single login belonging to the authenticated account.
// @Summary      Revoke login
// @Tags         Auth
// @Security     BearerAuth
// @Param        id path string true "Login ID"
// @Success      204 "No Content"
// @Failure      401 {object} common.ErrorResponse
// @Failure      404 {object} common.ErrorResponse
// @Router       /auth/logins/{id} [delete]
func (h *Handler) LogoutLogin(c fiber.Ctx) error {
	token := middleware.BearerToken(c)
	accountID := h.auth.AccountIDForAccess(token)
	currentLoginID := h.auth.LoginIDForAccess(token)
	targetID := c.Params("id")

	if err := h.auth.LogoutLogin(accountID, targetID); err != nil {
		if errors.Is(err, service.ErrLoginNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "login not found"})
		}
		log.Printf("auth: revoke login failed: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
	}

	if currentLoginID != "" && targetID == currentLoginID {
		_, isHTTPS := h.requestClientMeta(c, false)
		clearRefreshCookie(c, isHTTPS)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// LogoutAll revokes every active login for the authenticated account and clears the cookie.
// @Summary      Logout all devices
// @Tags         Auth
// @Produce      json
// @Security     BearerAuth
// @Success      200 {object} LogoutAllResponse
// @Failure      401 {object} common.ErrorResponse
// @Router       /auth/logout-all [post]
func (h *Handler) LogoutAll(c fiber.Ctx) error {
	token := middleware.BearerToken(c)
	accountID := h.auth.AccountIDForAccess(token)

	revoked, err := h.auth.LogoutAll(accountID)
	if err != nil {
		log.Printf("auth: logout-all failed: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
	}

	_, isHTTPS := h.requestClientMeta(c, false)
	clearRefreshCookie(c, isHTTPS)
	return c.JSON(LogoutAllResponse{Revoked: revoked})
}

// ChangePassword changes the control-plane password and invalidates all logins.
// @Summary      Change password
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request body ChangePasswordRequest true "Passwords"
// @Success      200 {object} OKResponse
// @Failure      400 {object} common.ErrorResponse
// @Failure      401 {object} common.ErrorResponse
// @Router       /auth/change-password [post]
func (h *Handler) ChangePassword(c fiber.Ctx) error {
	var req ChangePasswordRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "invalid JSON request body",
		})
	}

	if err := h.auth.ChangePassword(req.CurrentPassword, req.NewPassword); err != nil {
		switch {
		case errors.Is(err, service.ErrWeakPassword):
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
		case errors.Is(err, service.ErrInvalidCredentials):
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "invalid current password"})
		default:
			log.Printf("auth: change password failed: %v", err)
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
		}
	}

	_, isHTTPS := h.requestClientMeta(c, false)
	clearRefreshCookie(c, isHTTPS)
	return c.JSON(fiber.Map{"ok": true})
}

// ChangeUsername changes the control-plane username while keeping active logins.
// @Summary      Change username
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request body ChangeUsernameRequest true "Password and new username"
// @Success      200 {object} LoginOKResponse
// @Failure      400 {object} common.ErrorResponse
// @Failure      401 {object} common.ErrorResponse
// @Router       /auth/username [put]
func (h *Handler) ChangeUsername(c fiber.Ctx) error {
	var req ChangeUsernameRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "invalid JSON request body",
		})
	}

	if strings.TrimSpace(req.NewUsername) == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "username must not be empty"})
	}

	if err := h.auth.ChangeUsername(req.Password, req.NewUsername); err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidCredentials):
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "invalid password"})
		default:
			log.Printf("auth: change username failed: %v", err)
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
		}
	}

	return c.JSON(fiber.Map{"ok": true, "username": h.auth.Username()})
}
