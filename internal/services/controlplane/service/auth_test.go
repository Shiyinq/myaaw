package service

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func newTestAuth(t *testing.T) *AuthService {
	t.Helper()
	auth, err := NewAuthServiceAt(filepath.Join(t.TempDir(), "controlplane.db"))
	if err != nil {
		t.Fatalf("NewAuthServiceAt: %v", err)
	}
	t.Cleanup(func() { _ = auth.Close() })
	return auth
}

func newTestAuthWithChangedPassword(t *testing.T) (*AuthService, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "controlplane.db")
	auth, err := NewAuthServiceAt(path)
	if err != nil {
		t.Fatalf("NewAuthServiceAt: %v", err)
	}
	t.Cleanup(func() { _ = auth.Close() })
	if err := auth.ChangePassword(DefaultPassword, "secure-pass-123"); err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}
	return auth, path
}

func TestDummyBcryptHashIsValidCost10(t *testing.T) {
	err := bcrypt.CompareHashAndPassword(dummyBcryptHash, []byte("not-the-password"))
	if !errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
		t.Fatalf("dummyBcryptHash compare err = %v, want ErrMismatchedHashAndPassword", err)
	}
}

func TestAuthServiceSeedsDefaultUserAndWithholdsRefreshUntilPasswordChanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "controlplane.db")
	auth, err := NewAuthServiceAt(path)
	if err != nil {
		t.Fatalf("NewAuthServiceAt: %v", err)
	}
	defer auth.Close()

	if auth.Username() != DefaultUsername {
		t.Fatalf("username = %q, want %q", auth.Username(), DefaultUsername)
	}
	if auth.Role() != DefaultRole {
		t.Fatalf("role = %q, want %q", auth.Role(), DefaultRole)
	}
	if auth.UserID() != 0 {
		t.Fatalf("user id = %d, want 0", auth.UserID())
	}
	if !auth.MustChangePassword() {
		t.Fatal("seeded account should require password change")
	}

	var (
		storedUser string
		storedRole string
		storedUID  int
	)
	if err := auth.db.DB().QueryRow(`SELECT username, role, user_id FROM auth_account WHERE id = 1`).
		Scan(&storedUser, &storedRole, &storedUID); err != nil {
		t.Fatalf("query auth_account: %v", err)
	}
	if storedUser != DefaultUsername || storedRole != DefaultRole || storedUID != 0 {
		t.Fatalf("stored row = (%q, %q, %d)", storedUser, storedRole, storedUID)
	}

	// While MustChangePassword() is true, even a web login must NOT issue a persistent refresh token.
	pair, err := auth.Login(DefaultUsername, DefaultPassword, ClientMeta{
		Client: "web",
		IP:     "127.0.0.1",
	})
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if pair.AccessToken == "" || pair.AccessExpiresAt.IsZero() {
		t.Fatalf("unexpected pair: %+v", pair)
	}
	if pair.RefreshToken != "" {
		t.Fatal("expected empty refresh token while MustChangePassword() == true")
	}
	if !auth.Validate(pair.AccessToken) {
		t.Fatal("token should be valid")
	}

	var rtCount int
	if err := auth.db.DB().QueryRow(`SELECT COUNT(*) FROM auth_refresh_tokens`).Scan(&rtCount); err != nil || rtCount != 0 {
		t.Fatalf("auth_refresh_tokens count = %d, err = %v, want 0", rtCount, err)
	}
}

func TestAuthServiceLoadsConfiguredUserID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "controlplane.db")
	first, err := NewAuthServiceAt(path)
	if err != nil {
		t.Fatalf("NewAuthServiceAt: %v", err)
	}
	if _, err := first.db.DB().Exec(`UPDATE auth_account SET user_id = 42 WHERE id = 1`); err != nil {
		t.Fatalf("update user_id: %v", err)
	}
	_ = first.Close()

	auth, err := NewAuthServiceAt(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	defer auth.Close()
	if auth.UserID() != 42 {
		t.Fatalf("user id = %d, want 42", auth.UserID())
	}
	if auth.Role() != DefaultRole {
		t.Fatalf("role = %q, want %q", auth.Role(), DefaultRole)
	}
}

func TestAuthServiceRejectsInvalidCredentials(t *testing.T) {
	auth := newTestAuth(t)

	if _, err := auth.Login(DefaultUsername, "wrong", ClientMeta{}); err != ErrInvalidCredentials {
		t.Fatalf("err = %v, want ErrInvalidCredentials", err)
	}
	if _, err := auth.Login("other", DefaultPassword, ClientMeta{}); err != ErrInvalidCredentials {
		t.Fatalf("err = %v, want ErrInvalidCredentials", err)
	}
	if auth.Validate("not-a-token") {
		t.Fatal("unknown token should be invalid")
	}
}

func TestAuthServiceCLILoginNoRefreshToken(t *testing.T) {
	auth, _ := newTestAuthWithChangedPassword(t)

	pair, err := auth.Login(DefaultUsername, "secure-pass-123", ClientMeta{
		Client:    "",
		UserAgent: "curl/8.7.1",
		IP:        "127.0.0.1",
	})
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if pair.AccessToken == "" || pair.RefreshToken != "" {
		t.Fatalf("CLI login should return access token only, got %+v", pair)
	}
	var rtCount int
	if err := auth.db.DB().QueryRow(`SELECT COUNT(*) FROM auth_refresh_tokens`).Scan(&rtCount); err != nil || rtCount != 0 {
		t.Fatalf("CLI login created orphan refresh tokens: count=%d err=%v", rtCount, err)
	}
	info, err := auth.GetLogin(DefaultAccountID, pair.LoginID)
	if err != nil {
		t.Fatalf("GetLogin: %v", err)
	}
	if info.Client != "api" {
		t.Fatalf("client = %q, want api", info.Client)
	}
}

func TestAuthServiceRefreshRotationClampAndRestartPersistence(t *testing.T) {
	auth, dbPath := newTestAuthWithChangedPassword(t)
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	auth.now = func() time.Time { return now }

	pair, err := auth.Login(DefaultUsername, "secure-pass-123", ClientMeta{
		Client:     "desktop",
		DeviceName: "MacBook-Pro\x00",
		UserAgent:  "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 Safari/605.1.15",
		IP:         "127.0.0.1",
	})
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if pair.RefreshToken == "" || pair.LoginID == "" {
		t.Fatalf("expected refresh token and login id, got %+v", pair)
	}

	// Ensure raw refresh token is NEVER stored in DB, only SHA-256 hash.
	var storedHash string
	if err := auth.db.DB().QueryRow(`SELECT token_hash FROM auth_refresh_tokens WHERE login_id = ?`, pair.LoginID).Scan(&storedHash); err != nil {
		t.Fatalf("query token_hash: %v", err)
	}
	if storedHash == pair.RefreshToken || storedHash != sha256Hex(pair.RefreshToken) {
		t.Fatalf("token_hash mismatch: got %q", storedHash)
	}

	// Simulate API restart: new AuthService on same DB has empty in-memory access map.
	restarted, err := NewAuthServiceAt(dbPath)
	if err != nil {
		t.Fatalf("reload AuthService: %v", err)
	}
	defer restarted.Close()
	if restarted.Validate(pair.AccessToken) {
		t.Fatal("access token should not survive restart in memory")
	}

	// Advance 25 days and refresh -> sliding extends to day 55 (< day 90 absolute).
	now = now.Add(25 * 24 * time.Hour)
	restarted.now = func() time.Time { return now }
	ref1, err := restarted.Refresh(pair.RefreshToken, ClientMeta{IP: "100.64.1.23"})
	if err != nil {
		t.Fatalf("Refresh #1: %v", err)
	}
	if ref1.LoginID != pair.LoginID || ref1.RefreshToken == pair.RefreshToken {
		t.Fatalf("expected rotated token for same login, got %+v", ref1)
	}
	if !restarted.Validate(ref1.AccessToken) {
		t.Fatal("refreshed access token should be valid")
	}
	if restarted.LoginIDForAccess(ref1.AccessToken) != pair.LoginID {
		t.Fatalf("LoginIDForAccess = %q, want %q", restarted.LoginIDForAccess(ref1.AccessToken), pair.LoginID)
	}
	info, err := restarted.GetLogin(DefaultAccountID, pair.LoginID)
	if err != nil {
		t.Fatalf("GetLogin: %v", err)
	}
	if info.LastIP != "100.64.1.23" || info.CreatedIP != "127.0.0.1" || info.DeviceName != "MacBook-Pro" {
		t.Fatalf("unexpected login metadata: %+v", info)
	}
	if !info.ExpiresAt.Equal(now.Add(defaultRefreshTTL)) {
		t.Fatalf("expires_at = %v, want %v", info.ExpiresAt, now.Add(defaultRefreshTTL))
	}

	// Advance to day 50 (< day 55 sliding): extends sliding to day 80 (< day 90 absolute).
	now = now.Add(25 * 24 * time.Hour) // day 50
	ref2, err := restarted.Refresh(ref1.RefreshToken, ClientMeta{IP: "100.64.1.23"})
	if err != nil {
		t.Fatalf("Refresh #2: %v", err)
	}
	if !ref2.RefreshExpiresAt.Equal(now.Add(defaultRefreshTTL)) {
		t.Fatalf("Refresh #2 expires_at = %v, want %v", ref2.RefreshExpiresAt, now.Add(defaultRefreshTTL))
	}

	// Advance to day 75 (< day 80 sliding): next sliding (day 105) MUST be clamped to absolute_expires_at (day 90).
	now = now.Add(25 * 24 * time.Hour) // day 75
	ref3, err := restarted.Refresh(ref2.RefreshToken, ClientMeta{IP: "100.64.1.23"})
	if err != nil {
		t.Fatalf("Refresh #3: %v", err)
	}
	if !ref3.RefreshExpiresAt.Equal(pair.AbsoluteExpiresAt) {
		t.Fatalf("clamped RefreshExpiresAt = %v, want absolute %v", ref3.RefreshExpiresAt, pair.AbsoluteExpiresAt)
	}
	if !ref3.AbsoluteExpiresAt.Equal(pair.AbsoluteExpiresAt) {
		t.Fatalf("AbsoluteExpiresAt drifted: %v vs %v", ref3.AbsoluteExpiresAt, pair.AbsoluteExpiresAt)
	}

	// Advance past absolute expiry (day 91): refresh must be rejected.
	now = now.Add(16 * 24 * time.Hour) // day 91
	if _, err := restarted.Refresh(ref3.RefreshToken, ClientMeta{IP: "100.64.1.23"}); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("post-absolute refresh err = %v, want ErrInvalidToken", err)
	}
}

func TestAuthServiceRefreshReuseGraceAndPostGraceRevoke(t *testing.T) {
	auth, _ := newTestAuthWithChangedPassword(t)
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	auth.now = func() time.Time { return now }

	pair, err := auth.Login(DefaultUsername, "secure-pass-123", ClientMeta{Client: "web", IP: "127.0.0.1"})
	if err != nil {
		t.Fatalf("Login: %v", err)
	}

	// Rotate once.
	now = now.Add(time.Minute)
	ref1, err := auth.Refresh(pair.RefreshToken, ClientMeta{IP: "127.0.0.1"})
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}

	// Reusing old token within 10s grace window returns ErrRefreshInProgress and does NOT revoke login.
	now = now.Add(5 * time.Second)
	if _, err := auth.Refresh(pair.RefreshToken, ClientMeta{IP: "127.0.0.1"}); !errors.Is(err, ErrRefreshInProgress) {
		t.Fatalf("grace reuse err = %v, want ErrRefreshInProgress", err)
	}
	if !auth.Validate(ref1.AccessToken) {
		t.Fatal("grace window reuse must not revoke active access token")
	}

	// Reusing old token AFTER 10s grace window revokes the entire login + refresh tokens + access tokens.
	revokedCh, unsub := auth.SubscribeLoginRevoke(pair.LoginID)
	defer unsub()

	now = now.Add(10 * time.Second) // 15s after rotation
	if _, err := auth.Refresh(pair.RefreshToken, ClientMeta{IP: "127.0.0.1"}); !errors.Is(err, ErrTokenReuse) {
		t.Fatalf("post-grace reuse err = %v, want ErrTokenReuse", err)
	}
	if auth.Validate(ref1.AccessToken) {
		t.Fatal("post-grace reuse must immediately evict access tokens for that login")
	}
	select {
	case <-revokedCh:
	default:
		t.Fatal("expected revoke listener channel to be closed on reuse")
	}
	if _, err := auth.Refresh(ref1.RefreshToken, ClientMeta{IP: "127.0.0.1"}); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("newer refresh token from revoked login should fail with ErrInvalidToken, got %v", err)
	}
	info, err := auth.GetLogin(DefaultAccountID, pair.LoginID)
	if err != nil {
		t.Fatalf("GetLogin: %v", err)
	}
	if info.RevokedAt == nil || info.RevokedReason != "reuse" {
		t.Fatalf("expected revoked_reason=reuse, got %+v", info)
	}
}

func TestAuthServiceLogoutWithExpiredAccessTokenAndPerLoginRevoke(t *testing.T) {
	auth, _ := newTestAuthWithChangedPassword(t)
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	auth.now = func() time.Time { return now }

	web, err := auth.Login(DefaultUsername, "secure-pass-123", ClientMeta{Client: "web", IP: "100.64.1.1"})
	if err != nil {
		t.Fatalf("web login: %v", err)
	}
	desk, err := auth.Login(DefaultUsername, "secure-pass-123", ClientMeta{Client: "desktop", DeviceName: "Workstation", IP: "127.0.0.1"})
	if err != nil {
		t.Fatalf("desktop login: %v", err)
	}

	// Revoke desktop login from web -> desktop access & refresh fail immediately, web stays active.
	if err := auth.LogoutLogin(DefaultAccountID, desk.LoginID); err != nil {
		t.Fatalf("LogoutLogin: %v", err)
	}
	if auth.Validate(desk.AccessToken) {
		t.Fatal("revoked desktop access token should be invalid")
	}
	if _, err := auth.Refresh(desk.RefreshToken, ClientMeta{}); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("revoked desktop refresh err = %v", err)
	}
	if !auth.Validate(web.AccessToken) {
		t.Fatal("web access token should remain valid")
	}

	// Expire web access token, then logout with only refresh token -> must still revoke login.
	now = now.Add(20 * time.Minute)
	if auth.Validate(web.AccessToken) {
		t.Fatal("web access token should be expired")
	}
	if err := auth.Logout("", web.RefreshToken); err != nil {
		t.Fatalf("Logout with refresh only: %v", err)
	}
	if _, err := auth.Refresh(web.RefreshToken, ClientMeta{}); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("logged-out refresh should fail, got %v", err)
	}

	// Mismatched bearer (login A) + refresh cookie (login B) must revoke BOTH logins.
	loginA, err := auth.Login(DefaultUsername, "secure-pass-123", ClientMeta{Client: "web"})
	if err != nil {
		t.Fatalf("loginA: %v", err)
	}
	loginB, err := auth.Login(DefaultUsername, "secure-pass-123", ClientMeta{Client: "desktop"})
	if err != nil {
		t.Fatalf("loginB: %v", err)
	}
	if err := auth.Logout(loginA.AccessToken, loginB.RefreshToken); err != nil {
		t.Fatalf("mismatched Logout: %v", err)
	}
	if auth.Validate(loginA.AccessToken) || auth.Validate(loginB.AccessToken) {
		t.Fatal("mismatched Logout must revoke access tokens of both logins")
	}
	if _, err := auth.Refresh(loginA.RefreshToken, ClientMeta{}); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("loginA refresh should be revoked, got %v", err)
	}
	if _, err := auth.Refresh(loginB.RefreshToken, ClientMeta{}); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("loginB refresh should be revoked, got %v", err)
	}
}

func TestAuthServiceLogoutAllAndChangePasswordAndChangeUsername(t *testing.T) {
	auth, _ := newTestAuthWithChangedPassword(t)

	p1, err := auth.Login(DefaultUsername, "secure-pass-123", ClientMeta{Client: "web"})
	if err != nil {
		t.Fatalf("login 1: %v", err)
	}
	p2, err := auth.Login(DefaultUsername, "secure-pass-123", ClientMeta{Client: "desktop"})
	if err != nil {
		t.Fatalf("login 2: %v", err)
	}

	// ChangeUsername keeps active logins intact.
	if err := auth.ChangeUsername("wrong", "someone"); err != ErrInvalidCredentials {
		t.Fatalf("err = %v, want ErrInvalidCredentials", err)
	}
	if err := auth.ChangeUsername("secure-pass-123", "someone"); err != nil {
		t.Fatalf("ChangeUsername: %v", err)
	}
	if !auth.Validate(p1.AccessToken) || !auth.Validate(p2.AccessToken) {
		t.Fatal("ChangeUsername must keep active logins valid")
	}

	// LogoutAll revokes both.
	revoked, err := auth.LogoutAll(DefaultAccountID)
	if err != nil {
		t.Fatalf("LogoutAll: %v", err)
	}
	if revoked != 2 {
		t.Fatalf("revoked = %d, want 2", revoked)
	}
	if auth.Validate(p1.AccessToken) || auth.Validate(p2.AccessToken) {
		t.Fatal("LogoutAll must invalidate all access tokens")
	}
	if _, err := auth.Refresh(p1.RefreshToken, ClientMeta{}); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("LogoutAll must invalidate refresh tokens, got %v", err)
	}

	// ChangePassword atomically revokes logins with reason password_change.
	p3, err := auth.Login("someone", "secure-pass-123", ClientMeta{Client: "web"})
	if err != nil {
		t.Fatalf("login 3: %v", err)
	}
	if err := auth.ChangePassword("secure-pass-123", "short"); err != ErrWeakPassword {
		t.Fatalf("err = %v, want ErrWeakPassword", err)
	}
	if err := auth.ChangePassword("secure-pass-123", "brand-new-pass-456"); err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}
	if auth.Validate(p3.AccessToken) {
		t.Fatal("ChangePassword must invalidate existing access tokens")
	}
	if _, err := auth.Refresh(p3.RefreshToken, ClientMeta{}); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("ChangePassword must revoke refresh tokens, got %v", err)
	}
	info, err := auth.GetLogin(DefaultAccountID, p3.LoginID)
	if err != nil {
		t.Fatalf("GetLogin: %v", err)
	}
	if info.RevokedReason != "password_change" {
		t.Fatalf("revoked_reason = %q, want password_change", info.RevokedReason)
	}
}

func TestAuthServiceListLoginsStatusPaginationAndPrune(t *testing.T) {
	auth, _ := newTestAuthWithChangedPassword(t)
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	now := base
	auth.now = func() time.Time { return now }

	// Create 3 logins at the EXACT same second to verify (created_at DESC, id DESC) cursor tie-breaker.
	var ids []string
	for i := 0; i < 3; i++ {
		p, err := auth.Login(DefaultUsername, "secure-pass-123", ClientMeta{Client: "web"})
		if err != nil {
			t.Fatalf("login %d: %v", i, err)
		}
		ids = append(ids, p.LoginID)
	}

	page1, cursor1, err := auth.ListLogins(DefaultAccountID, "active", 2, "")
	if err != nil {
		t.Fatalf("ListLogins page 1: %v", err)
	}
	if len(page1) != 2 || cursor1 == "" {
		t.Fatalf("page1 len=%d cursor=%q", len(page1), cursor1)
	}
	page2, cursor2, err := auth.ListLogins(DefaultAccountID, "active", 2, cursor1)
	if err != nil {
		t.Fatalf("ListLogins page 2: %v", err)
	}
	if len(page2) != 1 || cursor2 != "" {
		t.Fatalf("page2 len=%d cursor=%q", len(page2), cursor2)
	}
	seen := map[string]bool{page1[0].ID: true, page1[1].ID: true, page2[0].ID: true}
	if len(seen) != 3 {
		t.Fatalf("cursor pagination duplicated or missed rows: %+v", seen)
	}

	// Revoke one login immediately.
	if err := auth.LogoutLogin(DefaultAccountID, ids[0]); err != nil {
		t.Fatalf("LogoutLogin: %v", err)
	}

	// Advance 31 days (> 30d sliding, < 90d absolute): remaining 2 logins must be "expired" in history, NOT active!
	now = base.Add(31 * 24 * time.Hour)
	active, _, err := auth.ListLogins(DefaultAccountID, "active", 50, "")
	if err != nil {
		t.Fatalf("ListLogins active: %v", err)
	}
	if len(active) != 0 {
		t.Fatalf("sliding-expired logins must not appear in active, got %d", len(active))
	}
	history, _, err := auth.ListLogins(DefaultAccountID, "history", 50, "")
	if err != nil {
		t.Fatalf("ListLogins history: %v", err)
	}
	if len(history) != 3 {
		t.Fatalf("history len = %d, want 3", len(history))
	}
	var revokedCount, expiredCount int
	for _, h := range history {
		switch h.Status(now) {
		case "revoked":
			revokedCount++
		case "expired":
			expiredCount++
		}
	}
	if revokedCount != 1 || expiredCount != 2 {
		t.Fatalf("history statuses: revoked=%d expired=%d, want 1/2", revokedCount, expiredCount)
	}

	// Sweep expired access tokens frees in-memory map.
	if swept := auth.SweepExpiredAccessTokens(); swept == 0 {
		t.Fatal("expected SweepExpiredAccessTokens to remove expired entries")
	}

	// Advance to base + 95 days: revoked login (revoked at base) is >90d past revoked_at -> pruned;
	// unrevoked logins have absolute_expires_at = base + 90d, so base+95d is only 5d past absolute -> kept!
	now = base.Add(95 * 24 * time.Hour)
	deleted, err := auth.Prune(context.Background())
	if err != nil {
		t.Fatalf("Prune #1: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("Prune #1 deleted = %d, want 1 (the revoked login)", deleted)
	}

	// Advance to base + 181 days (>90d past absolute_expires_at = base + 90d): remaining 2 pruned too!
	now = base.Add(181 * 24 * time.Hour)
	deleted, err = auth.Prune(context.Background())
	if err != nil {
		t.Fatalf("Prune #2: %v", err)
	}
	if deleted != 2 {
		t.Fatalf("Prune #2 deleted = %d, want 2", deleted)
	}
	var rtCount int
	if err := auth.db.DB().QueryRow(`SELECT COUNT(*) FROM auth_refresh_tokens`).Scan(&rtCount); err != nil || rtCount != 0 {
		t.Fatalf("expected cascading delete of auth_refresh_tokens, count=%d err=%v", rtCount, err)
	}
}

func TestAuthServiceStoresHashNotPlaintext(t *testing.T) {
	path := filepath.Join(t.TempDir(), "controlplane.db")
	auth, err := NewAuthServiceAt(path)
	if err != nil {
		t.Fatalf("NewAuthServiceAt: %v", err)
	}
	defer auth.Close()

	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	var hash string
	if err := db.QueryRow(`SELECT password_hash FROM auth_account WHERE id = 1`).Scan(&hash); err != nil {
		t.Fatalf("query password_hash: %v", err)
	}
	if hash == "" || strings.Contains(hash, DefaultPassword) || !strings.HasPrefix(hash, "$2") {
		t.Fatalf("unexpected stored password_hash: %q", hash)
	}
}

func TestAuthServiceGroupUploadSigning(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	auth := newTestAuth(t)

	exp, urls, err := auth.SignGroupUploads("grp-1", []string{"msg-1/photo.png"})
	if err != nil {
		t.Fatalf("SignGroupUploads: %v", err)
	}
	if exp == 0 || urls["msg-1/photo.png"] == "" {
		t.Fatalf("unexpected sign output: exp=%d urls=%+v", exp, urls)
	}
	q, err := url.ParseQuery(urls["msg-1/photo.png"])
	if err != nil {
		t.Fatalf("ParseQuery: %v", err)
	}
	expStr := q.Get("exp")
	sig := q.Get("sig")

	if !auth.ValidateGroupUploadSignature("grp-1", "msg-1", "photo.png", expStr, sig) {
		t.Fatal("valid group upload signature rejected")
	}
	if auth.ValidateGroupUploadSignature("grp-2", "msg-1", "photo.png", expStr, sig) {
		t.Fatal("cross-group replay must be rejected")
	}
	if auth.ValidateGroupUploadSignature("grp-1", "msg-2", "photo.png", expStr, sig) {
		t.Fatal("cross-message replay must be rejected")
	}
	if auth.ValidateMediaSignature("group:grp-1", "msg-1/photo.png", expStr, sig) {
		t.Fatal("group signature must not verify as agent media signature")
	}
	if _, _, err := auth.SignGroupUploads("grp-1", []string{"../etc/passwd"}); err == nil {
		t.Fatal("path traversal must be rejected")
	}
}
