package forward

import "errors"

// maxRequestBodySize limits the body sent to the Authz Server, as it is held in memory
const maxRequestBodySize = 10 * 1024 * 1024

const (
	LogTitle = "Forward Auth"

	DatabaseTable = "auth_sso_forward"

	DatabaseKeyAddress                = "address"
	DatabaseKeyResponseHeaders        = "responseHeaders"
	DatabaseKeyResponseClientHeaders  = "responseClientHeaders"
	DatabaseKeyRequestHeaders         = "requestHeaders"
	DatabaseKeyRequestIncludedCookies = "requestIncludedCookies"
	DatabaseKeyRequestExcludedCookies = "requestExcludedCookies"
	DatabaseKeyRequestIncludeBody     = "requestIncludeBody"
	DatabaseKeyUseXOriginalHeaders    = "useXOriginalHeaders"
	DatabaseKeyIgnoredPaths           = "ignoredPaths"

	HeaderXForwardedProto  = "X-Forwarded-Proto"
	HeaderXForwardedHost   = "X-Forwarded-Host"
	HeaderXForwardedURI    = "X-Forwarded-URI"
	HeaderXForwardedFor    = "X-Forwarded-For"
	HeaderXForwardedMethod = "X-Forwarded-Method"

	HeaderXOriginalURL    = "X-Original-URL"
	HeaderXOriginalIP     = "X-Original-IP"
	HeaderXOriginalMethod = "X-Original-Method"

	HeaderCookie   = "Cookie"
	HeaderLocation = "Location"

	HeaderUpgrade          = "Upgrade"
	HeaderConnection       = "Connection"
	HeaderTransferEncoding = "Transfer-Encoding"
	HeaderTE               = "TE"
	HeaderTrailers         = "Trailers"
	HeaderKeepAlive        = "Keep-Alive"
)

var (
	ErrInternalServerError = errors.New("internal server error")
	ErrUnauthorized        = errors.New("unauthorized")

	// ErrRequestBodyTooLarge is returned if a body cannot be sent to the Authz Server due to its size
	ErrRequestBodyTooLarge = errors.New("request body too large for forward auth")
)

var (
	doNotCopyHeaders = []string{
		HeaderUpgrade,
		HeaderConnection,
		HeaderTransferEncoding,
		HeaderTE,
		HeaderTrailers,
		HeaderKeepAlive,
	}
)
