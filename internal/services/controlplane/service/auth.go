package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	// DefaultUsername, DefaultPassword, and DefaultRole are seeded on first run.
	// Credentials can be changed after login through the auth endpoints.
	DefaultUsername = "myaaw"
	DefaultPassword = "myaawadmin"
	DefaultRole     = "admin"

	// DefaultAccountID refers to the single row in auth_account (id = 1).
	DefaultAccountID = 1

	// RefreshCookieName is the HttpOnly cookie carrying the opaque refresh token.
	RefreshCookieName = "myaaw_refresh"

	defaultAccessTTL          = 15 * time.Minute
	defaultRefreshTTL         = 30 * 24 * time.Hour
	defaultRefreshAbsoluteTTL = 90 * 24 * time.Hour
	refreshGraceWindow        = 10 * time.Second
	pruneRetention            = 90 * 24 * time.Hour
	pruneInterval             = 24 * time.Hour
	accessSweepInterval       = 5 * time.Minute

	defaultListLoginsLimit = 50
	maxListLoginsLimit     = 100
	minPasswordLength      = 8
)

// dummyBcryptHash is a valid cost-10 bcrypt hash used to equalize Login timing
// when the supplied username does not match the stored account.
var dummyBcryptHash = []byte("$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy")

var (
	ErrInvalidCredentials = errors.New("invalid username or password")
	ErrInvalidToken       = errors.New("invalid or expired token")
	ErrRefreshInProgress  = errors.New("refresh_in_progress")
	ErrTokenReuse         = errors.New("refresh token reuse detected")
	ErrLoginNotFound      = errors.New("login not found")
	ErrInvalidFilter      = errors.New("invalid login status filter")
	ErrInvalidCursor      = errors.New("invalid pagination cursor")
	ErrWeakPassword       = fmt.Errorf("password must be at least %d characters", minPasswordLength)
)

// TokenPair is returned by Login and Refresh.
// RefreshToken is empty for API/CLI clients and while MustChangePassword() is true.
type TokenPair struct {
	AccessToken       string
	AccessExpiresAt   time.Time
	RefreshToken      string
	RefreshExpiresAt  time.Time
	AbsoluteExpiresAt time.Time
	LoginID           string
}

// LoginInfo represents one row in auth_logins.
type LoginInfo struct {
	ID                string
	AccountID         int
	Client            string
	Browser           string
	OS                string
	DeviceName        string
	UserAgent         string
	CreatedIP         string
	LastIP            string
	CreatedAt         time.Time
	LastSeenAt        time.Time
	ExpiresAt         time.Time
	AbsoluteExpiresAt time.Time
	RevokedAt         *time.Time
	RevokedReason     string
}

// Status computes active | expired | revoked accurately against sliding/absolute expiry.
func (l LoginInfo) Status(now time.Time) string {
	if l.RevokedAt != nil {
		return "revoked"
	}
	if !l.ExpiresAt.After(now) {
		return "expired"
	}
	return "active"
}

type accessEntry struct {
	ExpiresAt time.Time
	AccountID int
	LoginID   string
}

type credentials struct {
	Username        string
	PasswordHash    string
	Role            string
	UserID          int
	PasswordChanged bool
	CreatedAt       string
	Settings        Settings
}

// AuthService stores the single control-plane user and persistent login/refresh
// records in controlplane.db while keeping short-lived access tokens in memory.
type AuthService struct {
	mu       sync.Mutex
	db       *ControlPlaneDB
	ownsDB   bool
	creds    credentials
	sessions map[string]accessEntry
	media    *MediaSigner
	now      func() time.Time

	accessTTL          time.Duration
	refreshTTL         time.Duration
	refreshAbsoluteTTL time.Duration

	trustedProxies *TrustedProxies
	loginLimiter   *BoundedRateLimiter
	refreshLimiter *BoundedRateLimiter

	revokeMu        sync.Mutex
	revokeListeners map[string]map[chan struct{}]struct{}
}

// NewAuthService opens ~/.myaaw/controlplane/controlplane.db and loads (or seeds)
// the control-plane account and settings.
func NewAuthService() (*AuthService, error) {
	cpdb, err := OpenControlPlaneDB()
	if err != nil {
		return nil, err
	}
	s, err := newAuthService(cpdb, true)
	if err != nil {
		_ = cpdb.Close()
		return nil, err
	}
	return s, nil
}

// NewAuthServiceWithDB initializes AuthService on a shared *ControlPlaneDB.
func NewAuthServiceWithDB(db *ControlPlaneDB) (*AuthService, error) {
	if db == nil {
		return nil, errors.New("controlplane db is required")
	}
	return newAuthService(db, false)
}

// NewAuthServiceAt opens a dedicated SQLite database at path (ideal for tests).
func NewAuthServiceAt(path string) (*AuthService, error) {
	cpdb, err := OpenControlPlaneDBAt(path)
	if err != nil {
		return nil, err
	}
	s, err := newAuthService(cpdb, true)
	if err != nil {
		_ = cpdb.Close()
		return nil, err
	}
	return s, nil
}

func newAuthService(cpdb *ControlPlaneDB, ownsDB bool) (*AuthService, error) {
	s := &AuthService{
		db:                 cpdb,
		ownsDB:             ownsDB,
		sessions:           make(map[string]accessEntry),
		media:              newMediaSignerOrNil(),
		now:                time.Now,
		accessTTL:          envDuration("MYAAW_AUTH_ACCESS_TTL", defaultAccessTTL),
		refreshTTL:         envDuration("MYAAW_AUTH_REFRESH_TTL", defaultRefreshTTL),
		refreshAbsoluteTTL: envDuration("MYAAW_AUTH_REFRESH_ABSOLUTE_TTL", defaultRefreshAbsoluteTTL),
		trustedProxies:     TrustedProxiesFromEnv(),
		loginLimiter:       NewLoginRateLimiter(),
		refreshLimiter:     NewRefreshRateLimiter(),
		revokeListeners:    make(map[string]map[chan struct{}]struct{}),
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func envDuration(name string, fallback time.Duration) time.Duration {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return fallback
	}
	return d
}

// Now returns the service's current UTC time (respecting test clocks).
func (s *AuthService) Now() time.Time {
	return s.now().UTC()
}

// TrustedProxies returns the configured trusted proxy matcher.
func (s *AuthService) TrustedProxies() *TrustedProxies {
	return s.trustedProxies
}

// AllowLogin checks the bounded per-IP + global login rate limiter.
func (s *AuthService) AllowLogin(ip string) (bool, time.Duration) {
	return s.loginLimiter.Allow(ip)
}

// AllowRefresh checks the bounded per-IP refresh rate limiter.
func (s *AuthService) AllowRefresh(ip string) (bool, time.Duration) {
	return s.refreshLimiter.Allow(ip)
}

// Close closes the underlying database when owned by this AuthService.
func (s *AuthService) Close() error {
	if s.ownsDB && s.db != nil {
		return s.db.Close()
	}
	return nil
}

func (s *AuthService) Username() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.creds.Username
}

// Role returns the control-plane account role (defaults to "admin").
func (s *AuthService) Role() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.creds.Role == "" {
		return DefaultRole
	}
	return s.creds.Role
}

// UserID returns the agent user ID associated with the control-plane login.
func (s *AuthService) UserID() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.creds.UserID
}

// MustChangePassword reports whether the account still uses the seeded password.
func (s *AuthService) MustChangePassword() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.creds.PasswordChanged
}

// Login validates credentials (timing-safe), records a row in auth_logins, and
// issues an access token plus (for web/desktop when password is changed) a
// persistent refresh token whose SHA-256 hash is stored in auth_refresh_tokens.
func (s *AuthService) Login(username, password string, meta ClientMeta) (TokenPair, error) {
	s.mu.Lock()
	storedUsername := s.creds.Username
	storedHash := s.creds.PasswordHash
	mustChange := !s.creds.PasswordChanged
	s.mu.Unlock()

	if username != storedUsername {
		// Equalize timing against username enumeration.
		_ = bcrypt.CompareHashAndPassword(dummyBcryptHash, []byte(password))
		return TokenPair{}, ErrInvalidCredentials
	}
	if err := bcrypt.CompareHashAndPassword([]byte(storedHash), []byte(password)); err != nil {
		return TokenPair{}, ErrInvalidCredentials
	}

	loginID, err := newLoginID()
	if err != nil {
		return TokenPair{}, err
	}
	accessToken, err := newToken()
	if err != nil {
		return TokenPair{}, err
	}

	client := NormalizeLoginClient(meta.Client)
	deviceName := ""
	if client == "desktop" {
		deviceName = SanitizeDeviceName(meta.DeviceName)
	}
	ua := SanitizeUserAgent(meta.UserAgent)
	browser, osName := ParseUserAgent(ua)
	ip := strings.TrimSpace(meta.IP)

	now := s.now().UTC()
	nowUnix := now.Unix()
	accessExpiresAt := now.Add(s.accessTTL)

	issueRefresh := (client == "web" || client == "desktop") && !mustChange
	var (
		refreshToken     string
		refreshHash      string
		refreshExpiresAt time.Time
		absExpiresAt     time.Time
		loginExpiresAt   time.Time
	)
	if issueRefresh {
		refreshToken, err = newToken()
		if err != nil {
			return TokenPair{}, err
		}
		refreshHash = sha256Hex(refreshToken)
		absExpiresAt = now.Add(s.refreshAbsoluteTTL)
		refreshExpiresAt = now.Add(s.refreshTTL)
		if refreshExpiresAt.After(absExpiresAt) {
			refreshExpiresAt = absExpiresAt
		}
		loginExpiresAt = refreshExpiresAt
	} else {
		loginExpiresAt = accessExpiresAt
		absExpiresAt = accessExpiresAt
	}

	ctx := context.Background()
	err = s.withImmediateTx(ctx, func(conn *sql.Conn) error {
		if _, err := conn.ExecContext(ctx, `
			INSERT INTO auth_logins (
				id, account_id, client, device_name, browser, os, user_agent,
				created_ip, last_ip, created_at, last_seen_at, expires_at, absolute_expires_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			loginID,
			DefaultAccountID,
			client,
			nullableString(deviceName),
			nullableString(browser),
			nullableString(osName),
			nullableString(ua),
			nullableString(ip),
			nullableString(ip),
			nowUnix,
			nowUnix,
			loginExpiresAt.Unix(),
			absExpiresAt.Unix(),
		); err != nil {
			return fmt.Errorf("insert auth_login: %w", err)
		}
		if issueRefresh {
			if _, err := conn.ExecContext(ctx, `
				INSERT INTO auth_refresh_tokens (token_hash, login_id, created_at, expires_at)
				VALUES (?, ?, ?, ?)`,
				refreshHash,
				loginID,
				nowUnix,
				refreshExpiresAt.Unix(),
			); err != nil {
				return fmt.Errorf("insert auth_refresh_token: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return TokenPair{}, err
	}

	s.mu.Lock()
	s.sessions[accessToken] = accessEntry{
		ExpiresAt: accessExpiresAt,
		AccountID: DefaultAccountID,
		LoginID:   loginID,
	}
	s.mu.Unlock()

	return TokenPair{
		AccessToken:       accessToken,
		AccessExpiresAt:   accessExpiresAt,
		RefreshToken:      refreshToken,
		RefreshExpiresAt:  refreshExpiresAt,
		AbsoluteExpiresAt: absExpiresAt,
		LoginID:           loginID,
	}, nil
}

// Refresh rotates a refresh token atomically under SQLite BEGIN IMMEDIATE,
// clamping the new sliding expiry to login.absolute_expires_at and detecting
// reuse (10s grace window vs post-grace full login revocation).
func (s *AuthService) Refresh(refreshToken string, meta ClientMeta) (TokenPair, error) {
	refreshToken = strings.TrimSpace(refreshToken)
	if refreshToken == "" {
		return TokenPair{}, ErrInvalidToken
	}
	if s.MustChangePassword() {
		return TokenPair{}, ErrInvalidToken
	}

	tokenHash := sha256Hex(refreshToken)
	newRefreshToken, err := newToken()
	if err != nil {
		return TokenPair{}, err
	}
	newRefreshHash := sha256Hex(newRefreshToken)
	newAccessToken, err := newToken()
	if err != nil {
		return TokenPair{}, err
	}

	now := s.now().UTC()
	nowUnix := now.Unix()
	ip := strings.TrimSpace(meta.IP)

	var (
		accountID         int
		loginID           string
		nextExpiresAt     time.Time
		absExpiresAt      time.Time
		reuseRevokedLogin string
		refreshErr        error
	)

	ctx := context.Background()
	txErr := s.withImmediateTx(ctx, func(conn *sql.Conn) error {
		var (
			tokenExpiresAt int64
			tokenRotatedAt sql.NullInt64
			tokenRevokedAt sql.NullInt64
			loginAbsExp    int64
			loginRevokedAt sql.NullInt64
		)
		err := conn.QueryRowContext(ctx, `
			SELECT t.login_id, t.expires_at, t.rotated_at, t.revoked_at,
			       l.account_id, l.absolute_expires_at, l.revoked_at
			FROM auth_refresh_tokens t
			JOIN auth_logins l ON l.id = t.login_id
			WHERE t.token_hash = ?`,
			tokenHash,
		).Scan(&loginID, &tokenExpiresAt, &tokenRotatedAt, &tokenRevokedAt, &accountID, &loginAbsExp, &loginRevokedAt)
		if errors.Is(err, sql.ErrNoRows) {
			refreshErr = ErrInvalidToken
			return nil
		}
		if err != nil {
			return fmt.Errorf("lookup refresh token: %w", err)
		}

		if tokenRevokedAt.Valid || loginRevokedAt.Valid || tokenExpiresAt <= nowUnix || loginAbsExp <= nowUnix {
			refreshErr = ErrInvalidToken
			return nil
		}

		handleRotated := func(rotatedUnix int64) error {
			graceSec := int64(refreshGraceWindow / time.Second)
			if nowUnix-rotatedUnix <= graceSec {
				refreshErr = ErrRefreshInProgress
				return nil
			}
			// Post-grace reuse: revoke login and all its refresh tokens atomically.
			if _, err := conn.ExecContext(ctx, `
				UPDATE auth_logins
				SET revoked_at = ?, revoked_reason = 'reuse'
				WHERE id = ? AND revoked_at IS NULL`,
				nowUnix, loginID,
			); err != nil {
				return fmt.Errorf("revoke reused login: %w", err)
			}
			if _, err := conn.ExecContext(ctx, `
				UPDATE auth_refresh_tokens
				SET revoked_at = ?
				WHERE login_id = ? AND revoked_at IS NULL`,
				nowUnix, loginID,
			); err != nil {
				return fmt.Errorf("revoke reused refresh tokens: %w", err)
			}
			reuseRevokedLogin = loginID
			refreshErr = ErrTokenReuse
			return nil
		}

		if tokenRotatedAt.Valid {
			return handleRotated(tokenRotatedAt.Int64)
		}

		res, err := conn.ExecContext(ctx, `
			UPDATE auth_refresh_tokens
			SET rotated_at = ?
			WHERE token_hash = ? AND rotated_at IS NULL AND revoked_at IS NULL`,
			nowUnix, tokenHash,
		)
		if err != nil {
			return fmt.Errorf("rotate refresh token: %w", err)
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("rotate rows affected: %w", err)
		}
		if affected != 1 {
			var rotatedNow sql.NullInt64
			if qErr := conn.QueryRowContext(ctx, `SELECT rotated_at FROM auth_refresh_tokens WHERE token_hash = ?`, tokenHash).Scan(&rotatedNow); qErr == nil && rotatedNow.Valid {
				return handleRotated(rotatedNow.Int64)
			}
			refreshErr = ErrInvalidToken
			return nil
		}

		absExpiresAt = time.Unix(loginAbsExp, 0).UTC()
		nextExpiresAt = now.Add(s.refreshTTL)
		if nextExpiresAt.After(absExpiresAt) {
			nextExpiresAt = absExpiresAt
		}
		nextExpUnix := nextExpiresAt.Unix()

		if _, err := conn.ExecContext(ctx, `
			INSERT INTO auth_refresh_tokens (token_hash, login_id, created_at, expires_at)
			VALUES (?, ?, ?, ?)`,
			newRefreshHash, loginID, nowUnix, nextExpUnix,
		); err != nil {
			return fmt.Errorf("insert rotated refresh token: %w", err)
		}

		if _, err := conn.ExecContext(ctx, `
			UPDATE auth_logins
			SET expires_at = ?, last_seen_at = ?, last_ip = COALESCE(NULLIF(?, ''), last_ip)
			WHERE id = ?`,
			nextExpUnix, nowUnix, ip, loginID,
		); err != nil {
			return fmt.Errorf("update auth_login on refresh: %w", err)
		}
		return nil
	})
	if txErr != nil {
		return TokenPair{}, txErr
	}
	if reuseRevokedLogin != "" {
		s.revokeAccessTokensForLogin(reuseRevokedLogin)
	}
	if refreshErr != nil {
		return TokenPair{}, refreshErr
	}

	accessExpiresAt := now.Add(s.accessTTL)
	s.mu.Lock()
	s.sessions[newAccessToken] = accessEntry{
		ExpiresAt: accessExpiresAt,
		AccountID: accountID,
		LoginID:   loginID,
	}
	s.mu.Unlock()

	return TokenPair{
		AccessToken:       newAccessToken,
		AccessExpiresAt:   accessExpiresAt,
		RefreshToken:      newRefreshToken,
		RefreshExpiresAt:  nextExpiresAt,
		AbsoluteExpiresAt: absExpiresAt,
		LoginID:           loginID,
	}, nil
}

func (s *AuthService) Validate(token string) bool {
	if token == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.sessions[token]
	if !ok {
		return false
	}
	if !entry.ExpiresAt.After(s.now()) {
		delete(s.sessions, token)
		return false
	}
	return true
}

// LoginIDForAccess returns the login_id bound to a valid in-memory access token.
func (s *AuthService) LoginIDForAccess(token string) string {
	if token == "" {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.sessions[token]
	if !ok {
		return ""
	}
	if !entry.ExpiresAt.After(s.now()) {
		delete(s.sessions, token)
		return ""
	}
	return entry.LoginID
}

// AccountIDForAccess returns the account_id bound to a valid access token (defaults to DefaultAccountID).
func (s *AuthService) AccountIDForAccess(token string) int {
	if token == "" {
		return DefaultAccountID
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.sessions[token]
	if !ok || !entry.ExpiresAt.After(s.now()) {
		return DefaultAccountID
	}
	if entry.AccountID <= 0 {
		return DefaultAccountID
	}
	return entry.AccountID
}

// Logout revokes the login(s) identified by the access token and/or refresh token.
// It is idempotent and succeeds even if either token is empty or already expired.
func (s *AuthService) Logout(accessToken, refreshToken string) error {
	accessToken = strings.TrimSpace(accessToken)
	refreshToken = strings.TrimSpace(refreshToken)

	var accessLoginID string
	if accessToken != "" {
		s.mu.Lock()
		if entry, ok := s.sessions[accessToken]; ok {
			accessLoginID = entry.LoginID
			delete(s.sessions, accessToken)
		}
		s.mu.Unlock()
	}

	var refreshHash string
	if refreshToken != "" {
		refreshHash = sha256Hex(refreshToken)
	}

	if accessLoginID == "" && refreshHash == "" {
		return nil
	}

	nowUnix := s.now().UTC().Unix()
	ctx := context.Background()
	var loginIDs []string
	if accessLoginID != "" {
		loginIDs = append(loginIDs, accessLoginID)
	}

	err := s.withImmediateTx(ctx, func(conn *sql.Conn) error {
		if refreshHash != "" {
			var refreshLoginID string
			err := conn.QueryRowContext(ctx,
				`SELECT login_id FROM auth_refresh_tokens WHERE token_hash = ?`,
				refreshHash,
			).Scan(&refreshLoginID)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("lookup refresh token on logout: %w", err)
			}
			if refreshLoginID != "" && refreshLoginID != accessLoginID {
				loginIDs = append(loginIDs, refreshLoginID)
			}
		}
		for _, id := range loginIDs {
			if _, err := conn.ExecContext(ctx, `
				UPDATE auth_logins
				SET revoked_at = ?, revoked_reason = 'logout'
				WHERE id = ? AND revoked_at IS NULL`,
				nowUnix, id,
			); err != nil {
				return fmt.Errorf("revoke login on logout: %w", err)
			}
			if _, err := conn.ExecContext(ctx, `
				UPDATE auth_refresh_tokens
				SET revoked_at = ?
				WHERE login_id = ? AND revoked_at IS NULL`,
				nowUnix, id,
			); err != nil {
				return fmt.Errorf("revoke refresh tokens on logout: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, id := range loginIDs {
		s.revokeAccessTokensForLogin(id)
	}
	return nil
}

// LogoutLogin revokes a single login belonging to accountID in one DB transaction
// and immediately evicts its in-memory access tokens.
func (s *AuthService) LogoutLogin(accountID int, loginID string) error {
	loginID = strings.TrimSpace(loginID)
	if loginID == "" {
		return ErrLoginNotFound
	}
	if accountID <= 0 {
		accountID = DefaultAccountID
	}

	nowUnix := s.now().UTC().Unix()
	ctx := context.Background()
	var notFound bool
	err := s.withImmediateTx(ctx, func(conn *sql.Conn) error {
		var existingRevoked sql.NullInt64
		err := conn.QueryRowContext(ctx,
			`SELECT revoked_at FROM auth_logins WHERE id = ? AND account_id = ?`,
			loginID, accountID,
		).Scan(&existingRevoked)
		if errors.Is(err, sql.ErrNoRows) {
			notFound = true
			return nil
		}
		if err != nil {
			return fmt.Errorf("lookup login to revoke: %w", err)
		}
		if _, err := conn.ExecContext(ctx, `
			UPDATE auth_logins
			SET revoked_at = ?, revoked_reason = 'logout'
			WHERE id = ? AND account_id = ? AND revoked_at IS NULL`,
			nowUnix, loginID, accountID,
		); err != nil {
			return fmt.Errorf("revoke login: %w", err)
		}
		if _, err := conn.ExecContext(ctx, `
			UPDATE auth_refresh_tokens
			SET revoked_at = ?
			WHERE login_id = ? AND revoked_at IS NULL`,
			nowUnix, loginID,
		); err != nil {
			return fmt.Errorf("revoke login refresh tokens: %w", err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if notFound {
		return ErrLoginNotFound
	}
	s.revokeAccessTokensForLogin(loginID)
	return nil
}

// LogoutAll revokes every active login and all refresh tokens for accountID,
// then clears all in-memory access tokens for accountID.
func (s *AuthService) LogoutAll(accountID int) (int, error) {
	if accountID <= 0 {
		accountID = DefaultAccountID
	}
	nowUnix := s.now().UTC().Unix()
	ctx := context.Background()
	var revoked int64

	err := s.withImmediateTx(ctx, func(conn *sql.Conn) error {
		res, err := conn.ExecContext(ctx, `
			UPDATE auth_logins
			SET revoked_at = ?, revoked_reason = 'logout_all'
			WHERE account_id = ? AND revoked_at IS NULL AND expires_at > ?`,
			nowUnix, accountID, nowUnix,
		)
		if err != nil {
			return fmt.Errorf("revoke all logins: %w", err)
		}
		revoked, _ = res.RowsAffected()

		if _, err := conn.ExecContext(ctx, `
			UPDATE auth_refresh_tokens
			SET revoked_at = ?
			WHERE revoked_at IS NULL
			  AND login_id IN (SELECT id FROM auth_logins WHERE account_id = ?)`,
			nowUnix, accountID,
		); err != nil {
			return fmt.Errorf("revoke all refresh tokens: %w", err)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	s.revokeAccessTokensForAccount(accountID)
	return int(revoked), nil
}

// ListLogins returns paginated logins filtered by status ("active", "history", or "all"),
// ordered newest first with a stable (created_at DESC, id DESC) cursor.
func (s *AuthService) ListLogins(accountID int, status string, limit int, cursor string) ([]LoginInfo, string, error) {
	if accountID <= 0 {
		accountID = DefaultAccountID
	}
	status = strings.ToLower(strings.TrimSpace(status))
	if status == "" {
		status = "active"
	}
	switch status {
	case "active", "history", "all":
	default:
		return nil, "", ErrInvalidFilter
	}

	if limit <= 0 {
		limit = defaultListLoginsLimit
	}
	if limit > maxListLoginsLimit {
		limit = maxListLoginsLimit
	}

	var (
		hasCursor       bool
		cursorCreatedAt int64
		cursorID        string
	)
	if strings.TrimSpace(cursor) != "" {
		var err error
		cursorCreatedAt, cursorID, err = decodeLoginCursor(cursor)
		if err != nil {
			return nil, "", ErrInvalidCursor
		}
		hasCursor = true
	}

	nowUnix := s.now().UTC().Unix()
	var conditions []string
	var args []any

	conditions = append(conditions, "account_id = ?")
	args = append(args, accountID)

	switch status {
	case "active":
		conditions = append(conditions, "revoked_at IS NULL AND expires_at > ?")
		args = append(args, nowUnix)
	case "history":
		conditions = append(conditions, "(revoked_at IS NOT NULL OR expires_at <= ?)")
		args = append(args, nowUnix)
	}

	if hasCursor {
		conditions = append(conditions, "(created_at < ? OR (created_at = ? AND id < ?))")
		args = append(args, cursorCreatedAt, cursorCreatedAt, cursorID)
	}

	query := `
		SELECT id, account_id, client, device_name, browser, os, user_agent,
		       created_ip, last_ip, created_at, last_seen_at, expires_at,
		       absolute_expires_at, revoked_at, revoked_reason
		FROM auth_logins
		WHERE ` + strings.Join(conditions, " AND ") + `
		ORDER BY created_at DESC, id DESC
		LIMIT ?`
	args = append(args, limit+1)

	rows, err := s.db.DB().Query(query, args...)
	if err != nil {
		return nil, "", fmt.Errorf("list auth_logins: %w", err)
	}
	defer rows.Close()

	items := make([]LoginInfo, 0, limit)
	for rows.Next() {
		info, err := scanLoginInfo(rows)
		if err != nil {
			return nil, "", fmt.Errorf("scan auth_login: %w", err)
		}
		items = append(items, info)
	}
	if err := rows.Err(); err != nil {
		return nil, "", fmt.Errorf("iterate auth_logins: %w", err)
	}

	var nextCursor string
	if len(items) > limit {
		items = items[:limit]
		last := items[len(items)-1]
		nextCursor = encodeLoginCursor(last.CreatedAt.Unix(), last.ID)
	}
	return items, nextCursor, nil
}

// GetLogin returns detailed metadata for a single login owned by accountID.
func (s *AuthService) GetLogin(accountID int, loginID string) (LoginInfo, error) {
	if accountID <= 0 {
		accountID = DefaultAccountID
	}
	loginID = strings.TrimSpace(loginID)
	if loginID == "" {
		return LoginInfo{}, ErrLoginNotFound
	}
	row := s.db.DB().QueryRow(`
		SELECT id, account_id, client, device_name, browser, os, user_agent,
		       created_ip, last_ip, created_at, last_seen_at, expires_at,
		       absolute_expires_at, revoked_at, revoked_reason
		FROM auth_logins
		WHERE id = ? AND account_id = ?`,
		loginID, accountID,
	)
	info, err := scanLoginInfo(row)
	if errors.Is(err, sql.ErrNoRows) {
		return LoginInfo{}, ErrLoginNotFound
	}
	if err != nil {
		return LoginInfo{}, fmt.Errorf("get auth_login: %w", err)
	}
	return info, nil
}

// ChangePassword updates the password hash, marks password_changed=1, and
// revokes every login & refresh token in a single atomic DB transaction.
// In-memory access tokens are cleared ONLY after the DB commit succeeds.
func (s *AuthService) ChangePassword(currentPassword, newPassword string) error {
	if len(newPassword) < minPasswordLength {
		return ErrWeakPassword
	}

	s.mu.Lock()
	storedHash := s.creds.PasswordHash
	s.mu.Unlock()

	if err := bcrypt.CompareHashAndPassword([]byte(storedHash), []byte(currentPassword)); err != nil {
		return ErrInvalidCredentials
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	// Re-verify password hash did not change while unlocked.
	if s.creds.PasswordHash != storedHash {
		if err := bcrypt.CompareHashAndPassword([]byte(s.creds.PasswordHash), []byte(currentPassword)); err != nil {
			return ErrInvalidCredentials
		}
	}

	now := s.now().UTC()
	nowRFC := now.Format(time.RFC3339)
	nowUnix := now.Unix()

	createdAt := s.creds.CreatedAt
	if createdAt == "" {
		createdAt = nowRFC
	}
	role := strings.TrimSpace(s.creds.Role)
	if role == "" {
		role = DefaultRole
	}

	ctx := context.Background()
	err = s.withImmediateTx(ctx, func(conn *sql.Conn) error {
		if _, err := conn.ExecContext(ctx, `
			INSERT INTO auth_account (id, username, password_hash, role, user_id, password_changed, created_at, updated_at)
			VALUES (1, ?, ?, ?, ?, 1, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				username         = excluded.username,
				password_hash    = excluded.password_hash,
				role             = excluded.role,
				user_id          = excluded.user_id,
				password_changed = 1,
				updated_at       = excluded.updated_at`,
			s.creds.Username,
			string(hash),
			role,
			s.creds.UserID,
			createdAt,
			nowRFC,
		); err != nil {
			return fmt.Errorf("update auth_account password: %w", err)
		}
		if _, err := conn.ExecContext(ctx, `
			UPDATE auth_logins
			SET revoked_at = ?, revoked_reason = 'password_change'
			WHERE account_id = ? AND revoked_at IS NULL AND expires_at > ?`,
			nowUnix, DefaultAccountID, nowUnix,
		); err != nil {
			return fmt.Errorf("revoke logins on password change: %w", err)
		}
		if _, err := conn.ExecContext(ctx, `
			UPDATE auth_refresh_tokens
			SET revoked_at = ?
			WHERE revoked_at IS NULL
			  AND login_id IN (SELECT id FROM auth_logins WHERE account_id = ?)`,
			nowUnix, DefaultAccountID,
		); err != nil {
			return fmt.Errorf("revoke refresh tokens on password change: %w", err)
		}
		return nil
	})
	if err != nil {
		return err
	}

	// Only mutate in-memory state after DB commit succeeds.
	s.creds.PasswordHash = string(hash)
	s.creds.PasswordChanged = true
	s.creds.CreatedAt = createdAt
	s.creds.Role = role
	s.sessions = make(map[string]accessEntry)
	s.notifyAllRevoked()
	return nil
}

// ChangeUsername updates the username while keeping active logins intact.
func (s *AuthService) ChangeUsername(password, newUsername string) error {
	newUsername = strings.TrimSpace(newUsername)
	if newUsername == "" {
		return errors.New("username must not be empty")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := bcrypt.CompareHashAndPassword([]byte(s.creds.PasswordHash), []byte(password)); err != nil {
		return ErrInvalidCredentials
	}
	s.creds.Username = newUsername
	return s.saveAccountLocked()
}

// SweepExpiredAccessTokens deletes expired entries from the in-memory access
// token map to prevent unbounded memory growth.
func (s *AuthService) SweepExpiredAccessTokens() int {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()

	removed := 0
	for token, entry := range s.sessions {
		if !entry.ExpiresAt.After(now) {
			delete(s.sessions, token)
			removed++
		}
	}
	return removed
}

// Prune deletes historical auth_logins (and cascading auth_refresh_tokens)
// older than 90 days past their revocation or absolute expiry, and sweeps
// expired in-memory access tokens.
func (s *AuthService) Prune(ctx context.Context) (int64, error) {
	cutoff := s.now().UTC().Add(-pruneRetention).Unix()
	var deleted int64
	err := s.withImmediateTx(ctx, func(conn *sql.Conn) error {
		res, err := conn.ExecContext(ctx, `
			DELETE FROM auth_logins
			WHERE COALESCE(revoked_at, absolute_expires_at) < ?`,
			cutoff,
		)
		if err != nil {
			return fmt.Errorf("prune auth_logins: %w", err)
		}
		deleted, _ = res.RowsAffected()
		return nil
	})
	s.SweepExpiredAccessTokens()
	return deleted, err
}

// StartMaintenance runs an immediate prune on startup plus periodic daily pruning
// and 5-minute in-memory access token sweeps until ctx is cancelled.
func (s *AuthService) StartMaintenance(ctx context.Context) {
	go func() {
		_, _ = s.Prune(ctx)

		pruneTicker := time.NewTicker(pruneInterval)
		sweepTicker := time.NewTicker(accessSweepInterval)
		defer pruneTicker.Stop()
		defer sweepTicker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-pruneTicker.C:
				_, _ = s.Prune(ctx)
			case <-sweepTicker.C:
				s.SweepExpiredAccessTokens()
			}
		}
	}()
}

// SubscribeLoginRevoke returns a channel closed when loginID is revoked
// (or when all logins are revoked), plus an unsubscribe cleanup function.
// Long-lived SSE/PTY streams can select on this channel to disconnect promptly.
func (s *AuthService) SubscribeLoginRevoke(loginID string) (<-chan struct{}, func()) {
	if loginID == "" {
		return nil, func() {}
	}
	ch := make(chan struct{})
	s.revokeMu.Lock()
	set := s.revokeListeners[loginID]
	if set == nil {
		set = make(map[chan struct{}]struct{})
		s.revokeListeners[loginID] = set
	}
	set[ch] = struct{}{}
	s.revokeMu.Unlock()

	unsub := func() {
		s.revokeMu.Lock()
		if set := s.revokeListeners[loginID]; set != nil {
			delete(set, ch)
			if len(set) == 0 {
				delete(s.revokeListeners, loginID)
			}
		}
		s.revokeMu.Unlock()
	}
	return ch, unsub
}

func (s *AuthService) revokeAccessTokensForLogin(loginID string) {
	if loginID == "" {
		return
	}
	s.mu.Lock()
	for token, entry := range s.sessions {
		if entry.LoginID == loginID {
			delete(s.sessions, token)
		}
	}
	s.mu.Unlock()
	s.notifyLoginRevoked(loginID)
}

func (s *AuthService) revokeAccessTokensForAccount(accountID int) {
	s.mu.Lock()
	for token, entry := range s.sessions {
		if entry.AccountID == accountID {
			delete(s.sessions, token)
		}
	}
	s.mu.Unlock()
	s.notifyAllRevoked()
}

func (s *AuthService) notifyLoginRevoked(loginID string) {
	s.revokeMu.Lock()
	set := s.revokeListeners[loginID]
	delete(s.revokeListeners, loginID)
	s.revokeMu.Unlock()

	for ch := range set {
		close(ch)
	}
}

func (s *AuthService) notifyAllRevoked() {
	s.revokeMu.Lock()
	all := s.revokeListeners
	s.revokeListeners = make(map[string]map[chan struct{}]struct{})
	s.revokeMu.Unlock()

	for _, set := range all {
		for ch := range set {
			close(ch)
		}
	}
}

func (s *AuthService) withImmediateTx(ctx context.Context, fn func(conn *sql.Conn) error) error {
	conn, err := s.db.DB().Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(context.Background(), `ROLLBACK`)
		}
	}()
	if err := fn(conn); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, `COMMIT`); err != nil {
		return err
	}
	committed = true
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanLoginInfo(scanner rowScanner) (LoginInfo, error) {
	var (
		info          LoginInfo
		deviceName    sql.NullString
		browser       sql.NullString
		osName        sql.NullString
		userAgent     sql.NullString
		createdIP     sql.NullString
		lastIP        sql.NullString
		createdAt     int64
		lastSeenAt    int64
		expiresAt     int64
		absExpiresAt  int64
		revokedAt     sql.NullInt64
		revokedReason sql.NullString
	)
	if err := scanner.Scan(
		&info.ID,
		&info.AccountID,
		&info.Client,
		&deviceName,
		&browser,
		&osName,
		&userAgent,
		&createdIP,
		&lastIP,
		&createdAt,
		&lastSeenAt,
		&expiresAt,
		&absExpiresAt,
		&revokedAt,
		&revokedReason,
	); err != nil {
		return LoginInfo{}, err
	}
	info.DeviceName = deviceName.String
	info.Browser = browser.String
	info.OS = osName.String
	info.UserAgent = userAgent.String
	info.CreatedIP = createdIP.String
	info.LastIP = lastIP.String
	info.CreatedAt = time.Unix(createdAt, 0).UTC()
	info.LastSeenAt = time.Unix(lastSeenAt, 0).UTC()
	info.ExpiresAt = time.Unix(expiresAt, 0).UTC()
	info.AbsoluteExpiresAt = time.Unix(absExpiresAt, 0).UTC()
	if revokedAt.Valid {
		t := time.Unix(revokedAt.Int64, 0).UTC()
		info.RevokedAt = &t
	}
	info.RevokedReason = revokedReason.String
	return info, nil
}

func encodeLoginCursor(createdAt int64, id string) string {
	raw := strconv.FormatInt(createdAt, 10) + ":" + id
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeLoginCursor(cursor string) (int64, string, error) {
	data, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(cursor))
	if err != nil {
		return 0, "", err
	}
	parts := strings.SplitN(string(data), ":", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return 0, "", errors.New("malformed cursor")
	}
	ts, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, "", err
	}
	return ts, parts[1], nil
}

func nullableString(v string) any {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	return v
}

func sha256Hex(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func newLoginID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "lg_" + hex.EncodeToString(buf), nil
}

func (s *AuthService) load() error {
	if err := s.loadOrSeedAccount(); err != nil {
		return err
	}
	return s.loadOrSeedSettings()
}

func (s *AuthService) loadOrSeedAccount() error {
	var (
		username        string
		passwordHash    string
		role            string
		userID          int
		passwordChanged int
		createdAt       string
	)
	err := s.db.DB().QueryRow(
		`SELECT username, password_hash, role, user_id, password_changed, created_at FROM auth_account WHERE id = 1`,
	).Scan(&username, &passwordHash, &role, &userID, &passwordChanged, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return s.seedAccount()
	}
	if err != nil {
		return fmt.Errorf("load auth_account: %w", err)
	}
	if username == "" || passwordHash == "" {
		return errors.New("controlplane auth_account is missing username or password_hash")
	}
	if strings.TrimSpace(role) == "" {
		role = DefaultRole
	}

	s.creds.Username = username
	s.creds.PasswordHash = passwordHash
	s.creds.Role = role
	s.creds.UserID = userID
	s.creds.PasswordChanged = passwordChanged != 0
	s.creds.CreatedAt = createdAt
	return nil
}

func (s *AuthService) seedAccount() error {
	hash, err := bcrypt.GenerateFromPassword([]byte(DefaultPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	now := s.now().UTC().Format(time.RFC3339)
	s.creds.Username = DefaultUsername
	s.creds.PasswordHash = string(hash)
	s.creds.Role = DefaultRole
	s.creds.UserID = 0
	s.creds.PasswordChanged = false
	s.creds.CreatedAt = now
	return s.saveAccountLocked()
}

func (s *AuthService) loadOrSeedSettings() error {
	var rawJSON string
	err := s.db.DB().QueryRow(`SELECT data_json FROM settings WHERE id = 1`).Scan(&rawJSON)
	if errors.Is(err, sql.ErrNoRows) {
		s.creds.Settings = DefaultSettings()
		return s.saveSettingsLocked()
	}
	if err != nil {
		return fmt.Errorf("load settings: %w", err)
	}

	var patch SettingsPatch
	if err := json.Unmarshal([]byte(rawJSON), &patch); err != nil {
		return fmt.Errorf("parse settings: %w", err)
	}
	defaults := DefaultSettings()
	// Older backups can store a plain mode without a named theme.
	if patch.Theme == nil && patch.ThemeMode != nil {
		defaults.Theme = ""
	}
	s.creds.Settings = defaults.Apply(patch)
	return nil
}

func (s *AuthService) saveAccountLocked() error {
	now := s.now().UTC().Format(time.RFC3339)
	createdAt := s.creds.CreatedAt
	if createdAt == "" {
		createdAt = now
		s.creds.CreatedAt = now
	}
	role := strings.TrimSpace(s.creds.Role)
	if role == "" {
		role = DefaultRole
		s.creds.Role = role
	}
	changed := 0
	if s.creds.PasswordChanged {
		changed = 1
	}
	_, err := s.db.DB().Exec(`
		INSERT INTO auth_account (id, username, password_hash, role, user_id, password_changed, created_at, updated_at)
		VALUES (1, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			username         = excluded.username,
			password_hash    = excluded.password_hash,
			role             = excluded.role,
			user_id          = excluded.user_id,
			password_changed = excluded.password_changed,
			updated_at       = excluded.updated_at`,
		s.creds.Username,
		s.creds.PasswordHash,
		role,
		s.creds.UserID,
		changed,
		createdAt,
		now,
	)
	return err
}

func (s *AuthService) saveSettingsLocked() error {
	data, err := json.Marshal(s.creds.Settings)
	if err != nil {
		return err
	}
	now := s.now().UTC().Format(time.RFC3339)
	_, err = s.db.DB().Exec(`
		INSERT INTO settings (id, data_json, updated_at)
		VALUES (1, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			data_json  = excluded.data_json,
			updated_at = excluded.updated_at`,
		string(data),
		now,
	)
	return err
}

func newToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
