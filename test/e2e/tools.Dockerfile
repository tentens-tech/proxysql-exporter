# Tools image for the e2e tests: curl to read /metrics and the MariaDB client
# to send queries through ProxySQL. It shares the network namespace with the
# exporter, like a container in the same pod.
FROM alpine:3.23@sha256:469c9ea410b9215eaee7976ba6c0639039b444be8e5d638f7abbada189971eb2
RUN apk add --no-cache curl mariadb-client
