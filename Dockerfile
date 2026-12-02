FROM golang:1.27-alpine AS builder

RUN apk add curl
RUN sh -c "$(curl --location https://taskfile.dev/install.sh)" -- -d -b /usr/local/bin

WORKDIR /src
COPY . .

RUN task build

FROM alpine:latest

RUN apk add --no-cache ca-certificates

COPY --from=builder /src/out/utena /bin/utena

# All config is env vars at runtime. UTENA_LISTEN defaults to 127.0.0.1:8484,
# which nothing outside the container can reach: set UTENA_LISTEN=0.0.0.0:8484.
ENTRYPOINT ["/bin/utena", "server"]
