package middleware

import (
	"net/url"
	"strings"

	"myaaw/internal/services/controlplane/service"

	"github.com/gofiber/fiber/v3"
)

// RequireAuth validates the bearer token issued by POST /auth/login or POST /auth/refresh.
// Subresource routes (/agents/:name/fs/raw, /groups/:id/uploads/:msgId/:file, and
// /agents/:name/project/preview/:token/...) may instead authenticate via short-lived
// HMAC-signed parameters. Raw bearer tokens in URL query strings (?token=) are not accepted.
func RequireAuth(auth *service.AuthService) fiber.Handler {
	return func(c fiber.Ctx) error {
		token := BearerToken(c)
		if token == "" {
			if mediaSignatureAllowed(c, auth) {
				return c.Next()
			}
			if groupUploadSignatureAllowed(c, auth) {
				return c.Next()
			}
			if projectPreviewAllowed(c, auth) {
				return c.Next()
			}
			if (isRawMediaPath(c) || isGroupUploadPath(c)) && (c.Query("exp") != "" || c.Query("sig") != "") {
				return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
					"error": "invalid or expired media signature",
				})
			}
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "missing bearer token",
			})
		}
		if auth.Validate(token) {
			return c.Next()
		}
		if mediaSignatureAllowed(c, auth) {
			return c.Next()
		}
		if groupUploadSignatureAllowed(c, auth) {
			return c.Next()
		}
		if projectPreviewAllowed(c, auth) {
			return c.Next()
		}
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "invalid or expired token",
		})
	}
}

// isRawMediaPath reports whether the request targets GET /agents/:name/fs/raw.
func isRawMediaPath(c fiber.Ctx) bool {
	if c.Method() != fiber.MethodGet {
		return false
	}
	parts := strings.Split(strings.Trim(c.Path(), "/"), "/")
	return len(parts) == 4 && parts[0] == "agents" && parts[2] == "fs" && parts[3] == "raw"
}

// mediaSignatureAllowed accepts a per-path signature on GET
// /agents/:name/fs/raw, so media elements can load without the session token.
func mediaSignatureAllowed(c fiber.Ctx, auth *service.AuthService) bool {
	if !isRawMediaPath(c) {
		return false
	}
	parts := strings.Split(strings.Trim(c.Path(), "/"), "/")
	agentName, err := url.PathUnescape(parts[1])
	if err != nil {
		return false
	}
	scopeKey := agentName
	if convID := strings.TrimSpace(c.Query("conversation_id")); convID != "" {
		scopeKey = scopeKey + ":" + convID
	}
	return auth.ValidateMediaSignature(scopeKey, c.Query("path"), c.Query("exp"), c.Query("sig"))
}

// isGroupUploadPath reports whether the request targets GET /groups/:id/uploads/:msgId/:file.
func isGroupUploadPath(c fiber.Ctx) bool {
	if c.Method() != fiber.MethodGet {
		return false
	}
	parts := strings.Split(strings.Trim(c.Path(), "/"), "/")
	return len(parts) == 5 && parts[0] == "groups" && parts[2] == "uploads"
}

// groupUploadSignatureAllowed accepts a per-upload HMAC signature on GET
// /groups/:id/uploads/:msgId/:file, so media elements can load without a bearer token.
func groupUploadSignatureAllowed(c fiber.Ctx, auth *service.AuthService) bool {
	if !isGroupUploadPath(c) {
		return false
	}
	parts := strings.Split(strings.Trim(c.Path(), "/"), "/")
	groupID, err1 := url.PathUnescape(parts[1])
	msgID, err2 := url.PathUnescape(parts[3])
	file, err3 := url.PathUnescape(parts[4])
	if err1 != nil || err2 != nil || err3 != nil {
		return false
	}
	return auth.ValidateGroupUploadSignature(groupID, msgID, file, c.Query("exp"), c.Query("sig"))
}

// projectPreviewAllowed accepts a signed preview token in the path on GET
// /agents/:name/project/preview/:token/... . The token travels in the path
// because an iframe's relative subresource requests would drop a query string.
func projectPreviewAllowed(c fiber.Ctx, auth *service.AuthService) bool {
	if c.Method() != fiber.MethodGet {
		return false
	}
	parts := strings.Split(strings.Trim(c.Path(), "/"), "/")
	if len(parts) < 5 || parts[0] != "agents" || parts[2] != "project" || parts[3] != "preview" {
		return false
	}
	_, ok := auth.ValidateProjectPreview(parts[1], parts[4])
	return ok
}

// BearerToken extracts the bearer token exclusively from the Authorization header.
func BearerToken(c fiber.Ctx) string {
	header := strings.TrimSpace(c.Get("Authorization"))
	if header == "" {
		return ""
	}

	// Swagger UI's apiKey auth sends the raw value. Accept both forms so the
	// same token works with "Bearer <token>" and with the plain token.
	parts := strings.SplitN(header, " ", 2)
	if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
		return strings.TrimSpace(parts[1])
	}
	return header
}
