FROM debian:13.8-slim
RUN apt-get update && apt-get install -y --no-install-recommends dnsmasq-base samba iproute2 \
    && useradd -M -s /usr/sbin/nologin bootuser && rm -rf /var/lib/apt/lists/*
COPY build/bootserved /usr/local/bin/
ENTRYPOINT ["/usr/local/bin/bootserved","serve","/session/profile.yaml","/media"]
