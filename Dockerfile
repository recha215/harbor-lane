FROM golang:1.22-alpine AS refresh-build
WORKDIR /src
COPY refresh/ ./
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o /refresh .

FROM alpine:3.20
RUN apk add --no-cache ca-certificates curl \
 && curl -fsSL -o /tmp/core.gz https://github.com/MetaCubeX/mihomo/releases/download/v1.19.33/mihomo-linux-amd64-compatible-v1.19.33.gz \
 && echo "386508bfb1c72c43b6a0eda73708ecdce82546581b0ebcb16366c53757c622b6  /tmp/core.gz" | sha256sum -c - \
 && gunzip -c /tmp/core.gz > /usr/local/bin/core \
 && curl -fsSL -o /tmp/edge.tar.gz https://github.com/caddyserver/caddy/releases/download/v2.11.9/caddy_2.11.9_linux_amd64.tar.gz \
 && echo "5b8cb7faf8726a2028ad96a66e54e6e81e8f361bc6175e5d22bbd997cc5177fb  /tmp/edge.tar.gz" | sha256sum -c - \
 && tar -xzf /tmp/edge.tar.gz -C /tmp caddy \
 && mv /tmp/caddy /usr/local/bin/edge \
 && rm -f /tmp/core.gz /tmp/edge.tar.gz \
 && apk del curl
COPY rootfs/ /
COPY --from=refresh-build /refresh /usr/local/bin/refresh
RUN chmod +x /usr/local/bin/start.sh /usr/local/bin/core /usr/local/bin/edge /usr/local/bin/refresh
EXPOSE 8080
CMD ["/bin/sh", "/usr/local/bin/start.sh"]
