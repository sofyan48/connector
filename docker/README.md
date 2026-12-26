# Connector Docker

Image: [`ghcr.io/sofyan48/connector`](https://github.com/sofyan48/connector/pkgs/container/connector)

## Usage

If you are attempting to access your service from outside your network, make sure to forward ports 80 and 443 to the Connector host to allow web traffic. If you know how to do this, great! If not, find the manufacturer of your router and search on how to do that. There are too many to be listed here. Read more about it from [whatismyip](https://www.whatismyip.com/port-forwarding/).

In the examples below, make sure to update `/path/to/connector/config/`. If a path is not provided, an anonymous Docker volume will be created instead to prevent data loss, but it is recommended to store the data at a defined host location or a named Docker volume.

Once setup, access the webui at `http://<host-ip>:8000` to configure Connector. Change the port in the URL if you changed the management port.

### Docker Run

```
docker run -d \
  --name connector \
  --restart unless-stopped \
  --add-host=host.docker.internal:host-gateway \
  -p 80:80 \
  -p 443:443 \
  -p 443:443/udp \
  -p 8000:8000 \
  -v /path/to/connector/config/:/opt/connector/config/ \
  -v /path/to/connector/plugin/:/opt/connector/plugin/ \
  -v /var/run/docker.sock:/var/run/docker.sock \
  -e TZ="America/New_York" \
  ghcr.io/sofyan48/connector:latest
```

### Docker Compose

```yml
services:
  connector:
    image: ghcr.io/sofyan48/connector:latest
    container_name: connector
    restart: unless-stopped
    ports:
      - 80:80
      - 443:443
      - 443:443/udp
      - 8000:8000
    volumes:
      - /path/to/connector/config/:/opt/connector/config/
      - /path/to/connector/plugin/:/opt/connector/plugin/
      - /var/run/docker.sock:/var/run/docker.sock
    extra_hosts:
      - "host.docker.internal:host-gateway"
    environment:
      FASTGEOIP: "true"
      TZ: "America/New_York"
```

### Ports

| Port | Details |
|:-|:-|
| `80` | HTTP traffic. |
| `443` | HTTPS traffic. |
| `443/udp` | HTTP/3 (QUIC). Only needed if HTTP/3 is enabled under **Gateway > Ingress**. |
| `8000` | Management interface. Can be changed with the `PORT` env. |

### Volumes

| Volume | Details |
|:-|:-|
| `/opt/connector/config/` | Connector configuration. |
| `/opt/connector/plugin/` | Connector plugins. |
| `/var/run/docker.sock` | Docker socket. Used for additional functionality with Connector. |

### Extra Hosts
| Host | Details |
|:-|:-|
| `host.docker.internal:host-gateway` | Resolves host.docker.internal to the host’s gateway IP on the Docker bridge network, allowing containers to access services running on the host machine. |

### Environment

Variables are the same as those in [Start Parameters](../README.md#start-parameters).

| Variable | Default | Details |
|:-|:-|:-|
| `AUTORENEW` | `86400` (Integer) | ACME auto TLS/SSL certificate renew check interval. |
| `CFGUPGRADE` | `true` (Boolean) | Enable auto config upgrade if breaking change is detected. |
| `DB` | `auto` (String) | Database backend to use (leveldb, boltdb, auto) Note that fsdb will be used on unsupported platforms like RISCV (default "auto"). |
| `DOCKER` | `true` (Boolean) | Run Connector in docker compatibility mode. |
| `EARLYRENEW` | `30` (Integer) | Number of days to early renew a soon expiring certificate. |
| `ENABLELOG` | `true` (Boolean) | Enable system wide logging, set to false for writing log to STDOUT only. |
| `FASTGEOIP` | `false`  (Boolean) | No longer has an effect, geoip lookups are always fast. |
| `MDNS` | `true` (Boolean) | Enable mDNS scanner and transponder. |
| `MDNSNAME` | `''` (String) | mDNS name, leave empty to use default (connector_{node-uuid}.local). |
| `NOAUTH` | `false` (Boolean) | Disable authentication for management interface. |
| `PLUGIN` | `/opt/connector/plugin/` (String) | Set the path for Connector plugins. Only change this if you know what you are doing. |
| `PORT` | `8000` (Integer) | Management web interface listening port |
| `SSHLB` | `false` (Boolean) | Allow loopback web ssh connection (DANGER). |
| `TZ` | `Etc/UTC` (String) | Define timezone using [standard tzdata values](https://en.wikipedia.org/wiki/List_of_tz_database_time_zones). |
| `UPDATE_GEOIP` | `false` (Boolean) | Download the latest GeoIP data and exit. |
| `UPSTREAMTIMEOUT` | `300` (Integer) | Seconds to wait for the response headers of upstreams without their own timeout, 0 to disable. |
| `VERSION` | `false` (Boolean) | Show version of this server. |
| `WEBROOT` | `./www` (String) | Static web server root folder. Only allow change in start parameters. |
| `ZEROTIER` | `false` (Boolean) | Enable ZeroTier functionality for GAN. |

> [!IMPORTANT]
> Contrary to the Connector README, Docker usage of the port flag should NOT include the colon. Ex: `-e PORT="8000"` for Docker run and `PORT: "8000"` for Docker compose.

### ZeroTier

If you are running with ZeroTier, make sure to add the following flags to ensure ZeroTier functionality:
  
`--cap_add NET_ADMIN` and `--device /dev/net/tun:/dev/net/tun`
`--environment ZEROTIER="true"`

Or for Docker Compose:
```
  cap_add:
    - NET_ADMIN
  devices:
    - /dev/net/tun:/dev/net/tun
  environment:
    ZEROTIER: "true"
```

### Plugins

Connector includes a (experimental) store to download and use official plugins right from inside Connector, no preparation required.
For those looking to use custom plugins, build your plugins and place them inside the volume `/path/to/connector/plugin/:/opt/connector/plugin/` (Adjust to your actual install location).

### Building

To build the Docker image:
  - Check out the repository/branch.
  - Run `make web` in `src/`, then copy the `src/` directory and the files `LICENSE` and `NOTICE` into the `docker/` (here) directory.
  - Run the build command with `docker build -t connector_build .`
  - You can now use the image `connector_build`
    - If you wish to change the image tag name, then modify `connector_build` in the previous step and then build again.

