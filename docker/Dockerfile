## Build Connector
FROM docker.io/golang:1.27.3-alpine3.24 AS build-connector
RUN mkdir -p /opt/connector/source/ &&\
    mkdir -p /usr/local/bin/

# If you build it yourself, run "make web" in the src directory first, as the admin panel is embedded into
# the binary. Then add the src directory and the files LICENSE and NOTICE into the docker directory.
COPY ./src/ /opt/connector/source/

WORKDIR /opt/connector/source/

# Releases set this to their tag
ARG VERSION="dev"

RUN go mod tidy &&\
    go build -ldflags "-X main.SYSTEM_VERSION=${VERSION}" -o /usr/local/bin/connector &&\
    chmod 755 /usr/local/bin/connector

# Build entrypoint
FROM docker.io/golang:1.27.3-alpine3.24 AS build-entrypoint

COPY ./entrypoint.go /opt/connector/entrypoint/

WORKDIR /opt/connector/entrypoint/

RUN go build -o /usr/local/bin/connector-entrypoint entrypoint.go &&\
    chmod 755 /usr/local/bin/connector-entrypoint

## Build ZeroTier
FROM docker.io/rust:1.99-alpine AS build-zerotier

WORKDIR /opt/zerotier/source/

RUN apk add --update --no-cache curl make gcc g++ linux-headers openssl-dev nano &&\
    mkdir -p /opt/zerotier/source/ &&\
    mkdir -p /usr/local/bin/ &&\
    curl -Lo ZeroTierOne.tar.gz https://codeload.github.com/zerotier/ZeroTierOne/tar.gz/refs/tags/1.14.2 &&\
    tar -xzvf ZeroTierOne.tar.gz &&\
    cd ZeroTierOne-* &&\
    make -f make-linux.mk &&\
    mv ./zerotier-one /usr/local/bin/zerotier-one &&\
    chmod 755 /usr/local/bin/zerotier-one

## Main
FROM docker.io/alpine:3.24

RUN apk add --update --no-cache tzdata sudo netcat-openbsd libressl-dev openssh ca-certificates libc6-compat libstdc++ &&\
    rm -rf /sbin/apk /var/cache/apk/* /tmp/* # Simple cleanup


COPY --from=build-zerotier /usr/local/bin/zerotier-one /usr/local/bin/zerotier-one
COPY --from=build-connector /usr/local/bin/connector /usr/local/bin/connector
COPY --from=build-entrypoint /usr/local/bin/connector-entrypoint /usr/local/bin/connector-entrypoint

# The AGPL requires these to come with the program
COPY ./LICENSE ./NOTICE /usr/share/doc/connector/

# The entrypoint also uses volumes at /opt/zoraxy/, the folder of earlier versions
RUN mkdir -p /opt/connector/plugin/ &&\
    echo "tun" | tee -a /etc/modules # For ZeroTier

WORKDIR /opt/connector/config/

ENV TZ="Etc/UTC"
ENV ZEROTIER="false"

ENV AUTORENEW="86400"
ENV CFGUPGRADE="true"
ENV DB="auto"
ENV DOCKER="true"
ENV EARLYRENEW="30"
ENV ENABLELOG="true"
ENV FASTGEOIP="false"
ENV MDNS="true"
ENV MDNSNAME="''"
ENV NOAUTH="false"
ENV PLUGIN="/opt/connector/plugin/"
ENV PORT="8000"
ENV SSHLB="false"
ENV UPDATE_GEOIP="false"
ENV VERSION="false"
ENV WEBROOT="./www"

VOLUME [ "/opt/connector/config/" ]

LABEL org.opencontainers.image.title="Connector"
LABEL org.opencontainers.image.description="HTTP reverse proxy, a modified version of Zoraxy"
LABEL org.opencontainers.image.source="https://github.com/sofyan48/connector"
LABEL org.opencontainers.image.licenses="AGPL-3.0-or-later"
# The container picker finds its own container with this label
LABEL io.github.sofyan48.connector.container-identifier="Connector"

ENTRYPOINT [ "/usr/local/bin/connector-entrypoint" ]

HEALTHCHECK --start-period=5s --interval=15s --timeout=5s --retries=3 CMD nc -vz 127.0.0.1 $PORT || exit 1

