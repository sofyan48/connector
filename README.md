# Connector

A general purpose HTTP reverse proxy and forwarding tool. Now written in Go!

### Features

- Simple to use interface with detail in-system instructions
- Reverse Proxy (HTTP/2 and HTTP/3)
  - Virtual Directory
  - WebSocket Proxy (automatic, no set-up needed) 
  - Basic Auth
  - Alias Hostnames
  - Custom Headers
  - Load Balancing
- Redirection Rules
- TLS / SSL setup and deploy
  - ACME features like auto-renew to serve your sites in http**s**
  - SNI support (and SAN certs)
  - DNS Challenge for Let's Encrypt and [these DNS providers](https://go-acme.github.io/lego/dns/)
- Blacklist / Whitelist by country or IP address (single IP, CIDR or wildcard for beginners)
- Security
  - Custom WAF rules per host, in the format of Google Cloud Armor, with a preview mode
  - OWASP Core Rule Set signatures for SQL injection and XSS
  - Scan Protection, bans automated scanners by User-Agent, trap paths and failed requests
  - Security Events, one searchable list of what the protections detected, with an optional AI analysis by OpenAI or a compatible server
- [Alerts](#alerts) by webhook and Telegram when something needs your attention
- [Domain API](#domain-api) for applications that serve the domains of their customers
- [MCP endpoint](#mcp-for-ai-clients) for AI clients such as Claude (read-only)
- Stream Proxy (TCP & UDP)
- Integrated Up-time Monitor
- Web-SSH Terminal
- Plugin System
- Utilities
  - CIDR IP converters
  - mDNS Scanner
  - Wake-On-Lan
  - Debug Forward Proxy
  - IP Scanner
  - Port Scanner
- Community Contributed Features
  - Forward-Auth Support (e.g. Authelia, Authentik)
  - Oauth2 Support 
  - reCAPTCHA 

- Others
  - Basic single-admin management mode
  - External permission management system for easy system integration
  - SMTP config for password reset
  - Dark Theme Mode

> [!NOTE]
> Connector is a modified version of [Zoraxy](https://github.com/tobychui/zoraxy) by tobychui and its contributors, changed by sofyan48 since December 2026. It is an independent project, not affiliated with or supported by the authors of Zoraxy. See [License](#license).
>
> The features under "Security", the alerts, the Domain API and the MCP endpoint are additions of Connector.

### Guides

The documentation is at [sofyan48.github.io/connector](https://sofyan48.github.io/connector/).

- [Installation](https://sofyan48.github.io/connector/install.html): install Connector with Docker or as a Linux service, and add your first website
- [API Integration](https://sofyan48.github.io/connector/api.html): add the domains of your customers from your application
- [MCP for AI Clients](https://sofyan48.github.io/connector/mcp.html): let Claude and other AI clients read the state of your node
- [Webhook Alerts](https://sofyan48.github.io/connector/alerts.html): receive alerts on your own server
- [Security](https://sofyan48.github.io/connector/security.html): WAF rules, Scan Protection and threat detection
- [Security Events](https://sofyan48.github.io/connector/events.html): see what was detected and analyze attacks
- [Connector Auth](https://sofyan48.github.io/connector/zorxauth.html): a login page for your hosts
- [Plugins](https://sofyan48.github.io/connector/plugins/html/): install plugins or write your own

## Installation

Use the [Docker image](docker/README.md), download a binary from the [releases](https://github.com/sofyan48/connector/releases), or build it from source. The [installation guide](docs/install.html) in `docs/` describes each step, including a systemd service.

## Build from Source

Requires Go 1.26.10 or higher, and [Bun](https://bun.sh) 1.4 or higher for the admin panel

```bash
git clone https://github.com/sofyan48/connector
cd ./connector/src/
go mod tidy
make build

sudo ./connector -port=:8000
```

`make build` builds the admin panel and embeds it into the binary. A plain `go build` also works, but only includes the panel if it was built before. See [src/web/README.md](src/web/README.md).

## Usage

Connector provides basic authentication system for standalone mode. To use it in standalone mode, follow the instructions below for your desired deployment platform.

### Standalone Mode

Standalone mode is the default mode for Connector. This allows a single account to manage your reverse proxy server just like a basic home router. This mode is suitable for new owners to homelabs or makers starting growing their web services into multiple servers. After the first start, open **Quick Start** in the management interface for a step by step setup.

#### Linux

```bash
sudo ./connector -port=:8000
```

#### Windows

Build the binary executable and double click the binary file to start it.

#### Raspberry Pi

The installation method is same as Linux. If you are using a Raspberry Pi 4 or newer models, build for arm64. For older version of Pis, build for arm (armv6) instead.

#### Other ARM SBCs or Android phone with Termux

The installation method is same as Linux. For other ARM SBCs, please refer to your SBC's CPU architecture and build for the one that is suitable for your device. 

#### Docker

See the [/docker](docker) folder for more details.

### Start Parameters

```
Usage of connector:
  -acmekeymode string
        File mode for ACME private key files (octal) (default "0600")
  -acmepublicmode string
        File mode for ACME certificate and metadata files (octal) (default "0644")
  -acmetestmode
        Run ACME in test/staging mode
  -autorenew int
        ACME auto TLS/SSL certificate renew check interval (seconds) (default 86400)
  -cfgupgrade
        Enable auto config upgrade if breaking change is detected (default true)
  -conf string
        Configuration folder path (default "./conf")
  -db string
        Database backend to use (leveldb, boltdb, auto) Note that fsdb will be used on unsupported platforms like RISCV (default "auto")
  -dbpath string
        Database path (default "./sys.db")
  -default_inbound_enabled
        If web server is enabled by default (default true)
  -default_inbound_port int
        Default web server listening port (default 443)
  -dev
        Use external web/dist folder for UI development and enable verbose logging
  -disablehttp2
        Disable HTTP/2 on the TLS listener and serve HTTP/1.1 only
  -docker
        Run Connector in docker compatibility mode
  -earlyrenew int
        Number of days to early renew a soon expiring certificate (days) (default 30)
  -enablelog
        Enable system wide logging, set to false for writing log to STDOUT only (default true)
  -fastgeoip
        No longer has an effect, geoip lookups are always fast. Kept for existing start scripts (default true)
  -h2_conn_buffer int
        HTTP/2 max upload buffer per connection in bytes, min 65536 (0 = Go default)
  -h2_max_concurrent_streams uint
        HTTP/2 max concurrent streams per connection (0 = Go default)
  -h2_stream_buffer int
        HTTP/2 max upload buffer per stream in bytes, min 65536 (0 = Go default)
  -h3_max_concurrent_streams uint
        HTTP/3 max concurrent streams per connection (0 = quic-go default)
  -idletimeout int
        Proxy server idle keep-alive connection timeout in seconds (0 = disabled) (default 300)
  -log string
        Log folder path (default "./log")
  -mdns
        Enable mDNS scanner and transponder (default true)
  -mdnsname string
        mDNS name, leave empty to use default (connector_{node-uuid}.local)
  -noauth
        Disable authentication for management interface
  -plugin string
        Plugin folder path (default "./plugins")
  -port string
        Management web interface listening port (default ":8000")
  -readheadertimeout int
        Proxy server read header timeout in seconds (0 = disabled) (default 30)
  -reset_ac
        Reset admin account username and password to default and exit
  -sshlb
        Allow loopback web ssh connection (DANGER)
  -stats_max_entries int
        Soft-cap per-dimension statistics maps at N entries; when exceeded the entries with the lowest request counts are dropped first (0 = unbounded) (default 20000)
  -tmp string
        Temporary folder path (default "./tmp")
  -update_geoip
        Download the latest GeoIP data and exit
  -upstreamtimeout int
        Time to wait for the response headers of upstreams without their own timeout in seconds (0 = disabled) (default 300)
  -uuid string
        sys.uuid file path (default "./sys.uuid")
  -version
        Show version of this server
  -webroot string
        Static web server root folder. Only allow change in start parameters (default "./www")
  -writetimeout int
        Proxy server write timeout in seconds (0 = disabled, recommended for long-running requests)
```

### External Permission Management Mode

If you already have an upstream reverse proxy server in place with permission management, you can use Connector in noauth mode. To enable noauth mode, start Connector with the following flag:

```bash
./connector -noauth=true
```

> [!WARNING]
> For security reasons, you should only enable no-auth if you are running Connector in a trusted environment or with another authentication management proxy in front.*

## Screenshots

![Dashboard with requests, network traffic and upstream status](img/screenshots/dashboard.jpg)

![List of proxy hosts](img/screenshots/hosts.jpg)

![Security settings of a host](img/screenshots/security.jpg)

## Global Area Network Controller

The ztnc plugin is maintained in a separate repository; see [ztnc](https://github.com/aroz-online/ztnc).

## Alerts

The [webhook guide](docs/alerts.html) in `docs/` has example receivers for Node.js and Python, and explains the delivery.

Connector can send messages to webhooks and Telegram chats when

- an upstream is down (not reachable or status 5xx) and when it is back online. This uses the uptime monitor, so hosts that have it turned off are not checked. That includes the hosts of the Domain API
- a certificate could not be renewed, or expires in 14, 7, 3 or 1 days
- Scan Protection banned a client. The first ban is sent at once, more bans are summarized
- there are many failed logins to the management interface, or somebody logs in from a new address

Add up to 20 channels under **Monitoring > Alerts** and select which of these alerts each one receives, e.g. upstreams for the operations team and logins for yourself. Send a test to each channel, then enable the alerts. For Telegram, create a bot with [@BotFather](https://t.me/BotFather) and send it a message first, as bots cannot start a chat.

The webhook receives a POST request with this JSON. Slack-compatible services show the `text`. `status` is `problem`, `resolved` or `info`, and `type` is `upstream`, `certificate`, `scanner`, `login` or `test`.

```json
{
  "node": "my-server",
  "text": "[my-server]\n🔴 Upstream is down: example.com\n...",
  "alerts": [
    {
      "type": "upstream",
      "status": "problem",
      "title": "Upstream is down: example.com",
      "message": "http://10.0.0.5:3000/ cannot be reached, 3 checks in a row failed.",
      "time": "2026-01-01T12:00:00Z"
    }
  ]
}
```

Alerts cannot be sent while Connector or its server is down. Use a monitor on another machine to notice that.

## Domain API

For multi-tenant applications. The [integration guide](docs/api.html) in `docs/` has example clients for Node.js and Python, all fields and all error codes.

There are two kinds of tenant domains:

- **Subdomains of your own domain**, e.g. `tenant.app.example.com`: no API needed. Create one proxy host `*.app.example.com` and a wildcard certificate with the DNS challenge. Your application finds the tenant by the `Host` header.
- **Domains of the tenants**, e.g. `customer.com`: your application adds them with the Domain API. Each domain gets its own proxy host, and a certificate that is renewed automatically.

### Setup

1. Under **Gateway > Ingress**, listen on port 443 with TLS, enable the HTTP server on port 80 and the redirect to HTTPS. Set an email address under **Certificates > ACME**.
2. Open **Extensions > Domain API** and enable the API.
3. Create a token for your application or CI/CD pipeline. It can publish every address that this node reaches, so keep it secret.

The API is served on the management port (8000 by default). Your application can reach it there through a private network. Do not open this port to the internet.

To use the API from outside, for example from a CI/CD pipeline, add a proxy host such as `connector.example.com` with the upstream `127.0.0.1:8000`, and send the requests to `https://connector.example.com/api/v1/...`. This host also serves the login page of the management interface. To publish only the API, give the host another upstream and add a virtual directory from `/api/v1` to `127.0.0.1:8000/api/v1`.

### Usage

Send the header `Authorization: Bearer <token>` with every request.

| Request | Result |
| --- | --- |
| `PUT /api/v1/domains/{domain}` | Adds the domain (201), or changes its upstream or checks it again (200). Body: `{"upstream": "http://10.0.0.5:3000"}`, optional for existing domains |
| `GET /api/v1/domains/{domain}` | State of the domain |
| `GET /api/v1/domains` | State of all domains |
| `DELETE /api/v1/domains/{domain}` | Removes the domain with its host and certificate (204) |

```json
{
  "domain": "customer.com",
  "upstream": "http://10.0.0.5:3000",
  "status": "waiting_dns",
  "error": "the domain has no DNS records yet",
  "next_check": "2026-12-25T09:03:05Z",
  "created": "2026-12-25T09:02:05Z"
}
```

| Status | Meaning |
| --- | --- |
| `waiting_dns` | The domain has no DNS records yet. Checked automatically for 7 days |
| `issuing` | The certificate is being obtained, or the domain waits for its turn: about 90 certificates per hour are requested. If `error` is set, for example because the domain points to another server, it is tried again at `next_check` |
| `active` | The domain has a valid certificate. If `error` is set, its renewal has a problem |
| `failed` | Given up. Send `PUT` again to retry |

Errors have the form `{"error": {"code": "conflict", "message": "..."}}`. A domain that another proxy host already serves, also by a wildcard, is refused with 409.

### Redirects

Turn on **Allow redirects** in the settings of the Domain API first, otherwise these requests are refused with 403. It applies to all tokens.

| Request | Result |
| --- | --- |
| `PUT /api/v1/redirects/{domain}` | Creates (201) or replaces (200) the redirect of a domain |
| `GET /api/v1/redirects/{domain}` | One redirect |
| `GET /api/v1/redirects` | All redirects created with the API |
| `DELETE /api/v1/redirects/{domain}` | Removes the redirect (204) |

```json
{
  "target": "https://www.example.com",
  "status_code": 301,
  "keep_path": true
}
```

Only `target` is required. `status_code` is 307 (default) or 301. With `keep_path` (default `true`) the path and query of the request are appended to the target.

- A redirect covers the whole domain, but not its subdomains. At most 1000 redirects are allowed.
- A redirect does not obtain a certificate. For visitors that use HTTPS, also add the same name with `PUT /api/v1/domains/{domain}`. The redirect goes first, the upstream of the domain is not used. Both have to be removed separately.
- Domains that are used by a proxy host or redirect of the administrator are refused with 409. A redirect that is edited under **Proxy > Redirection** in the management interface belongs to the administrator from then on.

> [!WARNING]
> Connector does not check who owns a domain. Your application must do this before adding it, e.g. with a TXT record. Domains behind a CDN are not supported, because their addresses are not those of your node.

## MCP for AI Clients

Connector can act as an MCP server, so an AI client such as a custom connector of Claude can read the state of your node. It is off by default and cannot change anything. The [MCP guide](docs/mcp.html) in `docs/` describes the setup, all parameters and the errors.

| Tool | Returns |
| --- | --- |
| `get_status` | Version, uptime and state of the proxy |
| `list_proxy_hosts` | Proxy hosts and their upstreams |
| `get_traffic_summary` | Traffic statistics |
| `get_uptime` | Results of the uptime monitor |
| `list_security_events` | Detections of the WAF, scan protection and rate limits |

To set it up, open **Extensions > MCP** in the management interface:

1. Turn on **Enable MCP** and save.
2. To use it from other machines, add a proxy host such as `mcp.example.com` with the target `localhost:5490`. Claude only connects over HTTPS on port 443. Claude Code on the same machine needs no host.
3. Create an access token, and follow the steps for Claude on the page.

Optional: to let users sign in with a username and password instead of a token, turn on **Sign in with username and password**. It uses Connector Auth, which needs a second domain for the login page and at least one user. Connector sets up both when you save.

If you change the port of MCP or Connector Auth, their hosts follow automatically. A port that is already in use is refused.

Tokens and connections can be revoked on the same page at any time.

> [!WARNING]
> Everything the tools return is sent to the AI client, including host names and upstream addresses. Keep "Mask client addresses" on unless you need full visitor addresses, and limit the MCP host to the addresses of your AI provider with an access rule if you can.

## Web SSH

Web SSH currently only supports Linux based OSes. The following platforms are supported:

- linux/amd64
- linux/arm64
- linux/armv6 (experimental)
- linux/386 (experimental)

### Loopback Connection

Loopback web SSH connections, by default, are disabled. This means that if you are trying to connect to an address like 127.0.0.1 or localhost, the system will reject your connection for security reasons. To enable loopback for testing or development purpose, use the following flags to override the loopback checking:

```bash
./connector -sshlb=true
```

## Community Contributions

These parts were contributed to Zoraxy by its community. Please report problems with Connector in [this repository](https://github.com/sofyan48/connector/issues), not to them.

- Forward Auth [@james-d-elliott](https://github.com/james-d-elliott)

  - (Legacy) Authelia Support added by [@7brend7](https://github.com/7brend7)

  - (Legacy) Authentik Support added by [@JokerQyou](https://github.com/JokerQyou)

- Oauth2 [@kjagosz](https://github.com/kjagosz)

- ACME

  - DNS Challenge by [@zen8841](https://github.com/zen8841)

- Docker Container List by [@eyerrock](https://github.com/eyerrock)

- Change Log [@Morethanevil](https://github.com/Morethanevil)

## Support the Original Authors

Connector would not exist without Zoraxy. You can donate to its authors here:

- [tobychui (Primary author)](https://paypal.me/tobychui)
- [PassiveLemon (Docker compatibility maintainer)](https://github.com/PassiveLemon)

## License

Connector is free software under the [GNU Affero General Public License v3](LICENSE). It comes without any warranty.

- Copyright (C) 2021-2026 tobychui and the Zoraxy contributors
- Copyright (C) 2026 sofyan48 for the modifications since December 2026

If you distribute a modified version, or let others use one over a network, you must offer them its source code under the same license. For that, change `SOURCE_URL` in [src/def.go](src/def.go) and [src/web/app/lib/source.ts](src/web/app/lib/source.ts), and the links in the HTML pages in `src/mod/`, to your own repository. [NOTICE](NOTICE) lists the parts under other licenses.

### Compatibility with Zoraxy

Connector has its own names for the plugin library (`connector_plugin`), the plugin headers (`X-Connector-*`) and the folders in the Docker image (`/opt/connector/`). The old names still work for existing setups:

- Plugins built with the `zoraxy_plugin` library run without changes. Connector also sends them the `X-Zoraxy-*` headers and the `zoraxy_*` fields, and accepts their `X-Zoraxy-*` headers. Plugins built with `connector_plugin` do not run on Zoraxy.
- Volumes mounted at `/opt/zoraxy/config/` and `/opt/zoraxy/plugin/` are used as long as the folders in `/opt/connector/` are empty.

These names changed without a fallback:

- Backends get the header value `X-Auth-Method: connector_sso` instead of `zoraxy_sso`. Adjust backends that check it.
- The OAuth scope of the MCP endpoint is `connector:read` instead of `zoraxy:read`. The scope is not checked, so existing clients keep working.
- Visitors with a solved CAPTCHA have to solve it once again.

### Third-Party Data

Connector ships with the [IP Geolocation by DB-IP](https://db-ip.com) "IP to Country Lite" database (via the [ip-location-db](https://github.com/sapics/ip-location-db) project) for country lookups, licensed under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/).
