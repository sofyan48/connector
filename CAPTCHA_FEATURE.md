# CAPTCHA Gating

This document describes the CAPTCHA gating feature of Connector. It comes from Zoraxy, the project Connector is based on.

## Overview

The CAPTCHA gating feature allows you to protect your endpoints with CAPTCHA challenges, similar to Cloudflare Turnstile. Users must solve a CAPTCHA before they can access protected endpoints. This feature supports both Cloudflare Turnstile and Google reCAPTCHA (v2 and v3).

## Features

- **Per-endpoint configuration**: Just like rate limiting, CAPTCHA can be enabled/disabled per endpoint
- **Multiple provider support**:
  - Cloudflare Turnstile
  - Google reCAPTCHA v2 (checkbox)
  - Google reCAPTCHA v3 (invisible with score)
- **Session management**: Validated users receive a session cookie (configurable duration)
- **Protected paths**: Limit the CAPTCHA to some path prefixes of an endpoint
- **Exception rules**: Exclude specific paths or IP ranges from CAPTCHA challenges
- **Modern UI**: Responsive CAPTCHA challenge pages with gradient backgrounds

## Configuration

### Admin Panel

Open **Proxy > Hosts**, select a host, and turn on **Require a CAPTCHA** in its **Security** tab.

### Per-Endpoint Settings

The panel sends these parameters to `/api/proxy/add` and `/api/proxy/edit`:

| Parameter | Type | Description |
|-----------|------|-------------|
| `captcha` | boolean | Enable/disable CAPTCHA for this endpoint |
| `captchaProvider` | integer | Provider type: `0` = Cloudflare Turnstile, `1` = Google reCAPTCHA |
| `captchaSiteKey` | string | Site key (public key) from your CAPTCHA provider |
| `captchaSecretKey` | string | Secret key (private key) from your CAPTCHA provider |
| `captchaSessionDuration` | integer | Session duration in seconds (default: 3600) |
| `captchaRecaptchaVersion` | string | For Google: "v2" or "v3" (default: "v2") |
| `captchaRecaptchaScore` | float | For Google reCAPTCHA v3: minimum score 0.0-1.0 (default: 0.5) |
| `captchaPathPrefixes` | string | Path prefixes to protect, separated by new lines, commas or semicolons. Empty protects all paths |

Both endpoints need a signed-in session and a CSRF token. An edit replaces all settings of the host, so parameters that are left out are reset. Only the CAPTCHA exception rules are kept. Use the admin panel to change single settings.

### Configuration Storage

CAPTCHA configuration is stored in the proxy endpoint configuration files (`.config` files in `conf/http_proxy/`). The configuration is persisted as part of the `ProxyEndpoint` struct in JSON format.

## How It Works

### Request Flow

1. **Request arrives** at protected endpoint
2. **Check path**: If protected paths are set and none matches → allow
3. **Check exceptions**: If path or IP matches exception rules → allow
4. **Check session cookie**: If valid session exists → allow
5. **Serve CAPTCHA challenge**: Display CAPTCHA page
6. **User solves CAPTCHA**
7. **Verification**: Submit token to provider API
8. **Create session**: On success, set cookie and allow access
9. **Redirect**: User is redirected to original destination

### Middleware Chain Order

The CAPTCHA middleware is positioned in the request chain as follows:

1. Scan Protection
2. Access Control (blacklist/whitelist)
3. Client certificates (mTLS)
4. Rate Limiting
5. Exploit Detection and custom WAF rules
6. **CAPTCHA Gating**
7. Authentication (Basic Auth / SSO)
8. Proxy to upstream

This ensures CAPTCHA verification happens after rate limiting but before authentication.

## CAPTCHA Exception Rules

You can exclude certain paths or IP addresses from CAPTCHA challenges. The rules are stored in `ExceptionRules` of the `CaptchaConfig` in the configuration file of the host. The admin panel and the API cannot set them.

Saving the host in the admin panel, or with `/api/proxy/edit`, keeps its exception rules. They are also kept while the CAPTCHA is off, and apply again when it is turned on.

### Exception Types

1. **Path-based exceptions**: Match by path prefix
   ```json
   {
     "RuleType": 0,
     "PathPrefix": "/api/v1/"
   }
   ```

2. **IP-based exceptions**: Match by IP or CIDR range
   ```json
   {
     "RuleType": 1,
     "CIDR": "192.168.1.0/24"
   }
   ```

   The client IP is resolved with the access rule of the host, the same way as
   for blacklists, whitelists and rate limiting. Forwarding headers such as
   `X-Real-IP`, `CF-Connecting-IP` or `X-Forwarded-For` are only honored when
   **Only trust proxy headers from trusted proxies** is on for that access rule and the
   connection comes from a trusted proxy. Otherwise the connection address is
   used. If Connector runs behind a CDN or another reverse proxy, turn
   this on and add the proxy under **Security > Trusted Proxy**, so IP-based exceptions match the real client address.

### Use Cases

- Exclude API endpoints from CAPTCHA
- Whitelist internal IP ranges
- Skip CAPTCHA for specific paths (e.g., `/health`, `/metrics`)

## Session Management

### Session Store

The CAPTCHA session store (`captcha.SessionStore`) is a global component that:
- Stores session IDs with their host and expiration time
- Uses `sync.Map` for thread-safe concurrent access
- Automatically cleans up expired sessions every 5 minutes

### Session Cookies

When a user successfully completes a CAPTCHA:
- A random 64-character session ID is generated
- A cookie named `connector_captcha_session` is set
- Cookie attributes:
  - `HttpOnly`: Yes (prevents JavaScript access)
  - `Secure`: Yes if TLS is enabled
  - `SameSite`: Lax
  - `MaxAge`: Configurable (default 1 hour)

A session is only valid on the host where the CAPTCHA was solved. Its cookie does not open other hosts, which can use a different provider or a stricter score.

## Provider Setup

### Cloudflare Turnstile

1. Sign up at https://dash.cloudflare.com/
2. Navigate to Turnstile section
3. Create a new site
4. Copy the **Site Key** and **Secret Key**
5. In the host, select the provider **Cloudflare Turnstile** (`captchaProvider=0`) and enter the keys

### Google reCAPTCHA v2

1. Visit https://www.google.com/recaptcha/admin
2. Register a new site
3. Select reCAPTCHA v2 (checkbox)
4. Copy the **Site Key** and **Secret Key**
5. Enter the keys in the host and select **Google reCAPTCHA**, which sets:
   - `captchaProvider=1`
   - `captchaRecaptchaVersion=v2`

### Google reCAPTCHA v3

1. Visit https://www.google.com/recaptcha/admin
2. Register a new site
3. Select reCAPTCHA v3
4. Copy the **Site Key** and **Secret Key**
5. Enter the keys in the host and select **Google reCAPTCHA**, which sets:
   - `captchaProvider=1`
   - `captchaRecaptchaVersion=v3`
   - `captchaRecaptchaScore=0.5` (adjust as needed)

## Custom Challenge Pages

To replace a built-in challenge page, put a file with one of these names in the `templates` folder of the web root (`./www/templates/` by default). The extension `.tmpl` also works.

- `captcha_cloudflare.html`
- `captcha_recaptcha_v2.html`
- `captcha_recaptcha_v3.html`

These are Go templates with the fields `.Domain`, `.SiteKey` and `.VerifyPath`.

## Code Structure

- `src/mod/dynamicproxy/captcha/`: Verification, sessions, exception rules and challenge pages
- `src/mod/dynamicproxy/dynamicproxy.go`: `handleCaptchaGating()`, used for HTTPS and for plain HTTP on port 80
- `src/mod/dynamicproxy/Server.go`: Order of the request chain
- `src/mod/dynamicproxy/typedef.go`: `RequireCaptcha` and `CaptchaConfig` of `ProxyEndpoint`
- `src/reverseproxy.go`: `parseCaptchaConfigFromRequest()` reads the parameters of the API
- `src/web/app/components/hosts/HostSecurity.vue`: Settings in the admin panel

### Key Functions

- `HandleVerification()`: Process CAPTCHA token verification and create the session
- `RenderChallenge()`: Render the challenge page
- `VerifyCloudflareToken()`: Verify Cloudflare Turnstile token
- `VerifyGoogleRecaptchaToken()`: Verify Google reCAPTCHA token
- `ShouldEnforcePath()`: Check if the path is protected
- `CheckException()`: Check if request matches exception rules
- `CheckSession()`: Check the session cookie

## Security Considerations

1. **Secret Key Protection**: Store CAPTCHA secret keys securely. They are stored in config files - ensure proper file permissions.

2. **Session Security**: Session IDs are cryptographically random (32 bytes from `crypto/rand`).

3. **Cookie Security**: Cookies use HttpOnly and Secure flags when TLS is enabled.

4. **Rate Limiting**: CAPTCHA works in conjunction with rate limiting, not as a replacement.

5. **Score Thresholds**: For reCAPTCHA v3, adjust the score threshold based on your traffic patterns (0.5 is a good starting point).

## Logging

CAPTCHA-related events are logged with the following identifiers:
- `captcha-required`: User was served a CAPTCHA challenge (403 status)

## Testing

### Manual Testing Steps

1. **Enable CAPTCHA on an endpoint**
2. **Access the endpoint** → Should show CAPTCHA challenge
3. **Complete CAPTCHA** → Should create session and allow access
4. **Access again** → Should bypass CAPTCHA (session valid)
5. **Wait for session expiry** → Should show CAPTCHA again

### Test with curl

```bash
# First request - should return CAPTCHA HTML
curl -i http://your-domain.com/

# After solving CAPTCHA in browser, copy session cookie
# Second request with session cookie - should proxy normally
curl -i -H "Cookie: connector_captcha_session=YOUR_SESSION_ID" http://your-domain.com/
```

## API Endpoints

The following API endpoints support CAPTCHA configuration:

- `POST /api/proxy/add`: Add new endpoint with CAPTCHA
- `POST /api/proxy/edit`: Edit existing endpoint CAPTCHA settings

## Future Enhancements

Potential improvements for future versions:

1. **Additional Providers**: Support for hCaptcha, FriendlyCaptcha
2. **Exception Rule Management**: Set exception rules in the admin panel and the API
3. **Analytics**: Track CAPTCHA solve rates and bot detection statistics
4. **Distributed Sessions**: Support for session sharing across multiple Connector instances

## Troubleshooting

### CAPTCHA not showing

- Check that `RequireCaptcha` is `true` in endpoint configuration
- Check that the site key and secret key are set, without them no CAPTCHA is shown
- Check that the path is one of the protected paths, if any are set
- Check logs for any errors

### Verification failures

- Verify Site Key and Secret Key are correct
- Check network connectivity to CAPTCHA provider APIs
- Ensure client IP detection is working correctly

### Session not persisting

- Check cookie settings in browser
- Verify session duration configuration
- Ensure cookies are not being blocked by browser settings

## Credits

Implemented following the existing Connector architecture patterns:
- Rate limiting implementation for reference
- Basic authentication exception rules for exception handling pattern
- Access control for IP filtering patterns

---

For questions or issues, please file a GitHub issue at https://github.com/sofyan48/connector/issues
