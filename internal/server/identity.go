package server

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/palemoky/fight-the-landlord/internal/storage"
)

const identityCookie = "ddz_guest"

// resolveIdentity runs before upgrading. SQLite failures never replace a valid cookie
// or silently create a temporary in-memory identity.
func (s *Server) resolveIdentity(r *http.Request) (identity *storage.GuestIdentity, headers http.Header, created bool, err error) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	identity, err = s.verifyCookieIdentity(ctx, r)
	if err != nil || identity != nil {
		return identity, nil, false, err
	}
	if _, cookieErr := r.Cookie(sessionCookie); cookieErr == nil || r.URL.Query().Has("account") {
		return nil, nil, false, nil
	}
	identity, token, err := s.store.CreateIdentity(ctx, GenerateNickname(), s.config.Server.IdentityTTLDuration())
	if err != nil {
		return nil, nil, false, err
	}
	headers = http.Header{}
	cookie := &http.Cookie{
		Name: identityCookie, Value: identity.ID + "." + token, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, Secure: s.config.Server.CookieSecure || r.TLS != nil,
		MaxAge: int(s.config.Server.IdentityTTLDuration() / time.Second), Expires: identity.ExpiresAt,
	}
	headers.Add("Set-Cookie", cookie.String())
	return identity, headers, true, nil
}

// verifyCookieIdentity returns no identity and no error when a new guest is needed.
// Storage failures propagate so an outage cannot replace an existing identity.
func (s *Server) verifyCookieIdentity(ctx context.Context, r *http.Request) (*storage.GuestIdentity, error) {
	cookie, err := r.Cookie(sessionCookie)
	legacy := errors.Is(err, http.ErrNoCookie)
	if legacy {
		cookie, err = r.Cookie(identityCookie)
	}
	if errors.Is(err, http.ErrNoCookie) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	id, token, _ := strings.Cut(cookie.Value, ".")
	identity, err := s.store.VerifyIdentity(ctx, id, token)
	if errors.Is(err, storage.ErrInvalidIdentity) {
		return nil, nil
	}
	if legacy && identity != nil && !time.Now().Before(identity.LegacyExpiry) {
		return nil, nil
	}
	return identity, err
}
