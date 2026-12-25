![](./img/title.png)

# Zoraxy

A general purpose HTTP reverse proxy and forwarding tool. Now written in Go!

### Features

- Simple to use interface with detail in-system instructions
- Reverse Proxy (HTTP/2)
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
  - Security Events, one searchable list of what the protections detected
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
> The features under "Security", the alerts, the Domain API and the MCP endpoint are additions of [this fork](https://github.com/sofyan48/zoraxy). The downloads below are the official releases and do not include them, build this repository from source instead.

## Downloads

[Windows](https://github.com/tobychui/zoraxy/releases/latest/download/zoraxy_windows_amd64.exe)
/ [Linux (amd64)](https://github.com/tobychui/zoraxy/releases/latest/download/zoraxy_linux_amd64)
/ [Linux (arm64)](https://github.com/tobychui/zoraxy/releases/latest/download/zoraxy_linux_arm64)

For other systems or architectures, please see [Releases](https://github.com/tobychui/zoraxy/releases/latest/) 

## Getting Started

[Installing Zoraxy Reverse Proxy: Your Gateway to Efficient Web Routing](https://geekscircuit.com/installing-zoraxy-reverse-proxy-your-gateway-to-efficient-web-routing/)

Thank you for the well written and easy to follow tutorial by Reddit user [itsvmn](https://www.reddit.com/user/itsvmn/)! 
If you have no background in setting up reverse proxy or web routing, you should check this out before you start setting up your Zoraxy. 

### Switching from Nginx / NPM? 
Check out our new (experimental) nginx to Zoraxy config converter!

[Launch Config Converter](https://zoraxy.aroz.org/nginx2zoraxy.html)

## Build from Source

Requires Go 1.23 or higher, and Node.js 22.12 or higher for the admin panel

```bash
git clone https://github.com/tobychui/zoraxy
cd ./zoraxy/src/
go mod tidy
make build

sudo ./zoraxy -port=:8000
```

`make build` builds the admin panel and embeds it into the binary. A plain `go build` also works, but only includes the panel if it was built before. See [src/web/README.md](src/web/README.md).

## Usage

Zoraxy provides basic authentication system for standalone mode. To use it in standalone mode, follow the instructions below for your desired deployment platform.

### Standalone Mode

Standalone mode is the default mode for Zoraxy. This allows a single account to manage your reverse proxy server just like a basic home router. This mode is suitable for new owners to homelabs or makers starting growing their web services into multiple servers. A full "Getting Started" guide can be found [here](https://github.com/tobychui/zoraxy/wiki/Getting-Started).

#### Linux

```bash
sudo ./zoraxy -port=:8000
```

Community-maintained `.deb` and `.rpm` packages of the official binaries, with a systemd service, are available at [fdefilippo/zoraxy-linux-packages](https://github.com/fdefilippo/zoraxy-linux-packages).

#### Windows

Download the binary executable and double click the binary file to start it.

#### Raspberry Pi

The installation method is same as Linux. If you are using a Raspberry Pi 4 or newer models, pick the arm64 release. For older version of Pis, use the arm (armv6) version instead.

#### Other ARM SBCs or Android phone with Termux

The installation method is same as Linux. For other ARM SBCs, please refer to your SBC's CPU architecture and pick the one that is suitable for your device. 

#### Docker

See the [/docker](https://github.com/tobychui/zoraxy/tree/main/docker) folder for more details.

### Start Parameters

```
Usage of zoraxy:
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
        Use external web folder for UI development
  -docker
        Run Zoraxy in docker compatibility mode
  -earlyrenew int
        Number of days to early renew a soon expiring certificate (days) (default 30)
  -enablelog
        Enable system wide logging, set to false for writing log to STDOUT only (default true)
  -experimental_proxy_protocol
        Enable PROXY protocol v1/v2 support for TLS listener (experimental)
  -fastgeoip
        Enable high speed geoip lookup, require 1GB extra memory (Not recommend for low end devices)
  -log string
        Log folder path (default "./log")
  -mdns
        Enable mDNS scanner and transponder (default true)
  -mdnsname string
        mDNS name, leave empty to use default (zoraxy_{node-uuid}.local)
  -noauth
        Disable authentication for management interface
  -plugin string
        Plugin folder path (default "./plugins")
  -port string
        Management web interface listening port (default ":8000")
  -reset_ac
        Reset admin account username and password to default and exit
  -sshlb
        Allow loopback web ssh connection (DANGER)
  -tmp string
        Temporary folder path (default "./tmp")
  -update_geoip
        Download the latest GeoIP data and exit
  -uuid string
        sys.uuid file path (default "./sys.uuid")
  -version
        Show version of this server
  -webroot string
        Static web server root folder. Only allow change in start paramters (default "./www")
```

### External Permission Management Mode

If you already have an upstream reverse proxy server in place with permission management, you can use Zoraxy in noauth mode. To enable noauth mode, start Zoraxy with the following flag:

```bash
./zoraxy -noauth=true
```

> [!WARNING]
> For security reasons, you should only enable no-auth if you are running Zoraxy in a trusted environment or with another authentication management proxy in front.*

## Screenshots

![](img/screenshots/1.png)

![](img/screenshots/2.png)

More screenshots on the wikipage [Screenshots](https://github.com/tobychui/zoraxy/wiki/Screenshots)!

## FAQ

There is a wikipage with [Frequently-Asked-Questions](https://github.com/tobychui/zoraxy/wiki/FAQ---Frequently-Asked-Questions)!

## Global Area Network Controller

The ztnc plugin is maintained in a separate repository; see [ztnc](https://github.com/aroz-online/ztnc).

## Alerts

Zoraxy can send messages to webhooks and Telegram chats when

- an upstream is down (not reachable or status 5xx) and when it is back online. This uses the uptime monitor, so hosts that have it turned off are not checked. That includes the hosts of the Domain API
- a certificate could not be renewed, or expires in 14, 7, 3 or 1 days
- Scan Protection banned a client. The first ban is sent at once, more bans are summarized
- there are many failed logins to the management interface, or somebody logs in from a new address

Add up to 20 channels under **Services > Alerts** and select which of these alerts each one receives, e.g. upstreams for the operations team and logins for yourself. Send a test to each channel, then enable the alerts. For Telegram, create a bot with [@BotFather](https://t.me/BotFather) and send it a message first, as bots cannot start a chat.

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

Alerts cannot be sent while Zoraxy or its server is down. Use a monitor on another machine to notice that.

## Domain API

For multi-tenant applications. There are two kinds of tenant domains:

- **Subdomains of your own domain**, e.g. `tenant.app.example.com`: no API needed. Create one proxy host `*.app.example.com` and a wildcard certificate with the DNS challenge. Your application finds the tenant by the `Host` header.
- **Domains of the tenants**, e.g. `customer.com`: your application adds them with the Domain API. Each domain gets its own proxy host, and a certificate that is renewed automatically.

### Setup

1. In the Ingress settings, listen on port 443 with TLS, enable the HTTP server on port 80 and the redirect to HTTPS. Set an email address for ACME in the certificate settings.
2. Open **Services > Domain API**, enter the allowed upstreams and the DNS targets (public IP addresses or hostnames of your node), then enable the API.
3. Create a token for your application.

The API is served on the management port (8000 by default). Let your application reach it through a private network, do not open this port to the internet.

### Usage

Send the header `Authorization: Bearer <token>` with every request.

| Request | Result |
| --- | --- |
| `PUT /api/v1/domains/{domain}` | Adds the domain (201), or checks it again (200). Optional body: `{"upstream": "http://10.0.0.5:3000"}` |
| `GET /api/v1/domains/{domain}` | State of the domain |
| `GET /api/v1/domains` | State of all domains |
| `DELETE /api/v1/domains/{domain}` | Removes the domain with its host and certificate (204) |

```json
{
  "domain": "customer.com",
  "upstream": "http://10.0.0.5:3000",
  "status": "waiting_dns",
  "error": "the domain has no DNS records yet",
  "dns_targets": ["edge.example.com"],
  "next_check": "2026-12-25T09:03:05Z",
  "created": "2026-12-25T09:02:05Z"
}
```

| Status | Meaning |
| --- | --- |
| `waiting_dns` | The DNS records do not point to one of `dns_targets` yet. Checked automatically for 7 days |
| `issuing` | The certificate is being obtained, or the domain waits for its turn: about 90 certificates per hour are requested. If `error` is set, it is tried again at `next_check` |
| `active` | The domain has a valid certificate. If `error` is set, its renewal has a problem |
| `failed` | Given up. Send `PUT` again to retry |

Errors have the form `{"error": {"code": "conflict", "message": "..."}}`. A domain that another proxy host already serves, also by a wildcard, is refused with 409.

> [!WARNING]
> Zoraxy does not check who owns a domain. Your application must do this before adding it, e.g. with a TXT record. Domains behind a CDN are not supported, because their addresses are not those of your node.

## MCP for AI Clients

Zoraxy can act as an MCP server, so an AI client such as a custom connector of Claude can read the state of your node. It is off by default and cannot change anything.

| Tool | Returns |
| --- | --- |
| `get_status` | Version, uptime and state of the proxy |
| `list_proxy_hosts` | Proxy hosts and their upstreams |
| `get_traffic_summary` | Traffic statistics |
| `get_uptime` | Results of the uptime monitor |
| `list_security_events` | Detections of the WAF, scan protection and rate limits |

To set it up, open **Services > MCP** in the management interface:

1. Enable the endpoint. It only listens on `127.0.0.1` (port 5490 by default).
2. Create a proxy host for it, e.g. `mcp.example.com` to `127.0.0.1:5490`, with a valid certificate. Claude connects from the internet and only supports port 443.
3. Choose how clients sign in:
   - **Access token**: create a token and send it in the header `Authorization: Bearer <token>`.
   - **OAuth**: users sign in with ZorxAuth and approve the connection. This needs a second public proxy host for the ZorxAuth gateway. Enter the client ID shown on the page in Claude, without a secret.
4. Add `https://mcp.example.com/mcp` as a custom connector in Claude.

Tokens and connections can be revoked on the same page at any time.

> [!WARNING]
> Everything the tools return is sent to the AI client, including host names and upstream addresses. Keep "Mask client IPs" on unless you need full visitor addresses, and limit the MCP host to the addresses of your AI provider with an access rule if you can.

## Web SSH

Web SSH currently only supports Linux based OSes. The following platforms are supported:

- linux/amd64
- linux/arm64
- linux/armv6 (experimental)
- linux/386 (experimental)

### Loopback Connection

Loopback web SSH connections, by default, are disabled. This means that if you are trying to connect to an address like 127.0.0.1 or localhost, the system will reject your connection for security reasons. To enable loopback for testing or development purpose, use the following flags to override the loopback checking:

```bash
./zoraxy -sshlb=true
```

## Community Maintained Sections

Some section of Zoraxy are contributed by our amazing community and if you have any issues regarding those sections, it would be more efficient if you can tag them directly when creating an issue report.

- Forward Auth [@james-d-elliott](https://github.com/james-d-elliott)

  - (Legacy) Authelia Support added by [@7brend7](https://github.com/7brend7)

  - (Legacy) Authentik Support added by [@JokerQyou](https://github.com/JokerQyou)

- Oauth2 [@kjagosz](https://github.com/kjagosz)

- ACME

  - ACME integration (Looking for maintainer)

  - DNS Challenge by [@zen8841](https://github.com/zen8841)

- Docker Container List by [@eyerrock](https://github.com/eyerrock)

- Change Log [@Morethanevil](https://github.com/Morethanevil)

### Looking for Maintainer

- ACME integration (Auto-renew & Zoraxy integration)

- Zoraxy Auth (Build-in basic SSO feature) 

- Logging (including analysis & attack prevention) Module

Thank you so much for your contributions!

### Notes on Security Advisories

Due to recent automated / AI generated advisories, we will no longer accept security advisories directly open on Github.

If you spot a secuity issue and want to create a security advisories, please contact us via Discord and provide your Github username. Then we will assign you an advisory number for filling in your advisory title. For advisories that do not have a advisory number, we will close it immediately.

**Updates 2026-06-26**

Due to recent floods of AI generated security advisory, Private vulnerability reporting feature of this repo is temporary closed. If you have a critical issue to report, you can reach our maintainer on Discord. 

## Sponsor This Project

If you like the project and want to support us, please consider a donation. You can use the links below

- [tobychui (Primary author)](https://paypal.me/tobychui)
- [PassiveLemon (Docker compatibility maintainer)](https://github.com/PassiveLemon)

## License

This project is open-sourced under AGPL. I open-sourced this project so everyone can check for security issues and benefit all users. **This software is intended to be free of charge. If you have acquired this software from a third-party seller, the authors of this repository bears no responsibility for any technical difficulties assistance or support.**

### Third-Party Data

Zoraxy ships with the [IP Geolocation by DB-IP](https://db-ip.com) "IP to Country Lite" database (via the [ip-location-db](https://github.com/sapics/ip-location-db) project) for country lookups, licensed under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/).
