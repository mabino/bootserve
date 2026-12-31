FROM golang:1.27.3-trixie AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY main.go profile.go server.go dashboard.html ./
RUN CGO_ENABLED=0 go build -trimpath -o /bootserved .

FROM debian:13.8-slim
RUN apt-get update && apt-get install -y --no-install-recommends dnsmasq-base samba iproute2 ca-certificates curl libarchive-tools libdigest-sha-perl 7zip \
    && useradd -M -s /usr/sbin/nologin bootuser && rm -rf /var/lib/apt/lists/*
COPY --from=builder /bootserved /usr/local/bin/
COPY runtime/media.sh /usr/local/bin/
ENTRYPOINT ["/usr/local/bin/bootserved","serve","/session/profile.yaml","/media"]
