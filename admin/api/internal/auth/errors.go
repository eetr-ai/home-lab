package auth

import "errors"

// errNoIssuer reports a verifier asked for without an identity provider to check
// against. It is a configuration mistake rather than a runtime condition, and it
// stops the process at startup rather than failing every request later.
var errNoIssuer = errors.New("no openid issuer configured")

// errNoUserInfo reports a provider whose discovery document names no userinfo
// endpoint, so nobody can be identified by email.
var errNoUserInfo = errors.New("the openid provider publishes no userinfo endpoint")

// ErrTokenRefused reports a token the provider itself would not accept, as
// opposed to a provider that could not be asked.
var ErrTokenRefused = errors.New("the provider refused the token")
