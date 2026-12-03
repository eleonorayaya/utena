# syntax=docker/dockerfile:1

# Stage 1: Build
FROM docker.io/golang:1.27.4-alpine3.24 AS builder

RUN go install github.com/go-task/task/v3/cmd/task@v3.54.0

WORKDIR /app

COPY . .

RUN task build

# Stage 2: Runtime
FROM docker.io/alpine:3.24

ENV UTENA_LISTEN=0.0.0.0:8484

RUN apk add --no-cache ca-certificates

COPY --from=builder /app/out/utena /bin/utena

ENTRYPOINT ["/bin/utena", "server"]
