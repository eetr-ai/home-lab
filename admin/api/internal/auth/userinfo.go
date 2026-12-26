package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// maxUserInfoBytes bounds what is read of a UserInfo response, which is a handful
// of claims.
const maxUserInfoBytes = 64 << 10

// UserInfo is what the provider says about the person a token belongs to.
type UserInfo struct {
	// ID is the provider's subject, for checking against the token's own.
	ID    string `json:"sub"`
	Email string `json:"email"`
	// EmailVerified says the provider has seen this person receive mail there. An
	// address somebody typed into a profile is not evidence of who they are.
	EmailVerified bool `json:"email_verified"`
}

// UserInfo asks the provider who a token belongs to.
//
// This exists because an access token here carries no email, so there is nothing
// in it to compare with a list of addresses. The token is the credential for the
// call, and it goes only to its own issuer.
//
// The two failures are kept apart. ErrTokenRefused means the provider looked at
// this token and said no, and signing in again may help; anything else means it
// could not be asked, and signing in again will not.
func (v *OIDCVerifier) UserInfo(ctx context.Context, rawToken string) (UserInfo, error) {
	if v.userInfoEndpoint == "" {
		return UserInfo{}, errNoUserInfo
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, v.userInfoEndpoint, http.NoBody)
	if err != nil {
		return UserInfo{}, fmt.Errorf("build the userinfo request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+rawToken)

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return UserInfo{}, fmt.Errorf("ask the provider for the caller's identity: %w", err)
	}
	defer func() { _ = response.Body.Close() }()

	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return UserInfo{}, fmt.Errorf("%w: userinfo answered %d", ErrTokenRefused, response.StatusCode)
	default:
		return UserInfo{}, fmt.Errorf("the provider's userinfo endpoint answered %d", response.StatusCode)
	}

	var info UserInfo
	if err := json.NewDecoder(io.LimitReader(response.Body, maxUserInfoBytes)).Decode(&info); err != nil {
		return UserInfo{}, fmt.Errorf("read the provider's userinfo response: %w", err)
	}
	return info, nil
}
