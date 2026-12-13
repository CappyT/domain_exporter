FROM alpine:3@sha256:69447917796609cfd4bc55d0e4989e311549510ca3c5ee4eb768e25dce5f78bc
ARG TARGETPLATFORM
RUN apk upgrade --no-cache
EXPOSE 9222
ENTRYPOINT ["/usr/bin/domain_exporter"]
COPY $TARGETPLATFORM/domain_exporter_*.apk /tmp/
RUN apk add --allow-untrusted /tmp/domain_exporter_*.apk
