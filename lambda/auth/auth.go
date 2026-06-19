package auth

import (
	"crypto/subtle"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/awserr"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/service/ssm"
)

// This package gates write requests (POST/PUT/DELETE). Reads are public.
// Writes require BOTH:
//   1. a valid bearer token (the real gate), and
//   2. a source IP on the allowlist — but only when one is configured.
//
// Both bits of config live in SSM (not in code or the repo), named by the
// Lambda environment:
//
//	ADMIN_TOKEN_PARAM  SSM SecureString holding the admin token.
//	                   Default: /holmstedet/admin-token.
//	ADMIN_IPS_PARAM    SSM String holding an optional comma-separated allowlist
//	                   of IPs/CIDRs (e.g. "203.0.113.4/32, 198.51.100.0/24").
//	                   Default: /holmstedet/admin-ips. When the parameter is
//	                   absent or empty, the IP check is skipped and the token
//	                   alone gates writes — so a rotated home IP can never lock
//	                   you out entirely. Values are fetched once per warm
//	                   container and never logged.

const (
	defaultTokenParam = "/holmstedet/admin-token"
	defaultIPsParam   = "/holmstedet/admin-ips"
)

var (
	tokenMu     sync.Mutex
	cachedToken string // populated lazily on first success; failures are not cached

	ipsMu     sync.Mutex
	cachedIPs string // the raw allowlist; "" is a valid (token-only) value
	ipsLoaded bool   // distinguishes "loaded and empty" from "not loaded yet"
)

// loadParam fetches a single SSM parameter value, decrypting SecureStrings.
func loadParam(name string, decrypt bool) (string, error) {
	sess := session.Must(session.NewSession())
	out, err := ssm.New(sess).GetParameter(&ssm.GetParameterInput{
		Name:           aws.String(name),
		WithDecryption: aws.Bool(decrypt),
	})
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(aws.StringValue(out.Parameter.Value)), nil
}

// adminToken loads the admin token from SSM, caching the value for the lifetime
// of the warm Lambda. Errors are NOT cached, so a transient SSM failure (or a
// parameter created moments after a cold start) is retried on the next request.
func adminToken() (string, error) {
	tokenMu.Lock()
	defer tokenMu.Unlock()

	if cachedToken != "" {
		return cachedToken, nil
	}

	paramName := os.Getenv("ADMIN_TOKEN_PARAM")
	if paramName == "" {
		paramName = defaultTokenParam
	}

	val, err := loadParam(paramName, true)
	if err != nil {
		return "", err
	}
	cachedToken = val
	return cachedToken, nil
}

// adminIPsRaw loads the IP allowlist from SSM, caching it for the warm Lambda.
// A missing parameter is treated as "not configured" (empty) rather than an
// error, so writes degrade to token-only instead of locking out. Successful
// loads (including an empty value) are cached; errors are not.
func adminIPsRaw() (string, error) {
	ipsMu.Lock()
	defer ipsMu.Unlock()

	if ipsLoaded {
		return cachedIPs, nil
	}

	paramName := os.Getenv("ADMIN_IPS_PARAM")
	if paramName == "" {
		paramName = defaultIPsParam
	}

	val, err := loadParam(paramName, false)
	if err != nil {
		if aerr, ok := err.(awserr.Error); ok && aerr.Code() == ssm.ErrCodeParameterNotFound {
			cachedIPs, ipsLoaded = "", true // not configured → token-only
			return "", nil
		}
		return "", err
	}

	cachedIPs, ipsLoaded = val, true
	return cachedIPs, nil
}

// Authorize decides whether a write request may proceed. It returns (response,
// false) with a ready-to-send rejection when the request is denied, or
// (zero, true) when it should continue. Call it only for write methods.
//
// Fails closed: if the token can't be loaded, every write is rejected.
func Authorize(request events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, bool) {
	expected, err := adminToken()
	if err != nil || expected == "" {
		return deny(http.StatusInternalServerError, "Authorization unavailable"), false
	}

	provided := bearerToken(request.Headers)
	// Constant-time compare so a wrong token can't be guessed by timing.
	if subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) != 1 {
		return deny(http.StatusUnauthorized, "Unauthorized"), false
	}

	allowlist, err := adminIPsRaw()
	if err != nil {
		// Config exists but couldn't be read — fail closed rather than silently
		// dropping the IP layer. (The token already loaded from the same SSM, so
		// this is an unexpected, transient condition.)
		return deny(http.StatusInternalServerError, "Authorization unavailable"), false
	}
	if !ipAllowed(allowlist, request.RequestContext.Identity.SourceIP) {
		return deny(http.StatusForbidden, "Forbidden"), false
	}

	return events.APIGatewayProxyResponse{}, true
}

// bearerToken pulls the credential from the Authorization header. The header
// name is matched case-insensitively (API Gateway preserves the client's
// casing). Both "Bearer <token>" and a bare "<token>" are accepted.
func bearerToken(headers map[string]string) string {
	for name, value := range headers {
		if !strings.EqualFold(name, "Authorization") {
			continue
		}
		if parts := strings.SplitN(value, " ", 2); len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
			return strings.TrimSpace(parts[1])
		}
		return strings.TrimSpace(value)
	}
	return ""
}

// ipAllowed reports whether sourceIP is on the given comma-separated allowlist
// of IPs/CIDRs. An empty allowlist means "not configured" and lets the token
// alone gate the request.
func ipAllowed(raw, sourceIP string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return true
	}

	ip := net.ParseIP(strings.TrimSpace(sourceIP))
	if ip == nil {
		return false
	}

	for _, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if strings.Contains(entry, "/") {
			if _, network, err := net.ParseCIDR(entry); err == nil && network.Contains(ip) {
				return true
			}
			continue
		}
		if allowed := net.ParseIP(entry); allowed != nil && allowed.Equal(ip) {
			return true
		}
	}
	return false
}

func deny(status int, message string) events.APIGatewayProxyResponse {
	return events.APIGatewayProxyResponse{
		StatusCode: status,
		Body:       message,
	}
}
