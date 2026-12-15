package service

import (
	"fmt"
	"strings"
)

// SignMedia signs one page of media paths for the dashboard.
func (s *AuthService) SignMedia(agent string, paths []string) (int64, map[string]string, error) {
	if s.media == nil {
		return 0, nil, fmt.Errorf("media signing is unavailable")
	}
	exp, suffixes := s.media.SignPaths(agent, paths)
	return exp, suffixes, nil
}

// ValidateMediaSignature authorises a signed /fs/raw request without a bearer
// token. The signature covers the agent, the path, and its expiry.
func (s *AuthService) ValidateMediaSignature(agent, path, exp, sig string) bool {
	if s.media == nil {
		return false
	}
	return s.media.Verify(agent, path, exp, sig)
}

// SignGroupUploads signs one batch of group upload paths ("<msgId>/<storedName>").
// Each signature is bound to the group ID and exact upload segment pair so it
// cannot be replayed across groups or against agent /fs/raw routes.
func (s *AuthService) SignGroupUploads(groupID string, paths []string) (int64, map[string]string, error) {
	if s.media == nil {
		return 0, nil, fmt.Errorf("media signing is unavailable")
	}
	if !isSafeSingleSegment(groupID) {
		return 0, nil, fmt.Errorf("invalid group id")
	}
	scopeKey := "group:" + groupID
	suffixes := make(map[string]string, len(paths))
	var maxExp int64
	for _, raw := range paths {
		msgID, file, ok := splitGroupUploadPath(raw)
		if !ok {
			return 0, nil, fmt.Errorf("invalid group upload path")
		}
		suffix, exp := s.media.SignPath(scopeKey, "upload:"+msgID+"/"+file)
		suffixes[raw] = suffix
		if exp > maxExp {
			maxExp = exp
		}
	}
	return maxExp, suffixes, nil
}

// ValidateGroupUploadSignature authorises a signed GET /groups/:id/uploads/:msgId/:file
// request without a bearer token.
func (s *AuthService) ValidateGroupUploadSignature(groupID, msgID, file, exp, sig string) bool {
	if s.media == nil {
		return false
	}
	if !isSafeSingleSegment(groupID) || !isSafeSingleSegment(msgID) || !isSafeSingleSegment(file) {
		return false
	}
	return s.media.Verify("group:"+groupID, "upload:"+msgID+"/"+file, exp, sig)
}

func splitGroupUploadPath(raw string) (string, string, bool) {
	parts := strings.Split(raw, "/")
	if len(parts) != 2 {
		return "", "", false
	}
	if !isSafeSingleSegment(parts[0]) || !isSafeSingleSegment(parts[1]) {
		return "", "", false
	}
	return parts[0], parts[1], true
}

func isSafeSingleSegment(seg string) bool {
	if seg == "" || seg == "." || seg == ".." {
		return false
	}
	if strings.ContainsAny(seg, "/\\\x00") {
		return false
	}
	return true
}

// SignProjectPreview issues a short-lived preview token for one project root.
func (s *AuthService) SignProjectPreview(agent, path string) (string, int64, error) {
	if s.media == nil {
		return "", 0, fmt.Errorf("media signing is unavailable")
	}
	token, exp := s.media.SignProjectToken(agent, path)
	return token, exp, nil
}

// ValidateProjectPreview authorises a preview request without a bearer token.
func (s *AuthService) ValidateProjectPreview(agent, token string) (string, bool) {
	if s.media == nil {
		return "", false
	}
	return s.media.VerifyProjectToken(agent, token)
}

// newMediaSignerOrNil keeps the server running when the key cannot be created;
// signed URLs stay disabled and the WebUI falls back to the session token.
func newMediaSignerOrNil() *MediaSigner {
	signer, err := NewMediaSigner()
	if err != nil {
		return nil
	}
	return signer
}
