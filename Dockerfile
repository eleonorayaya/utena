# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM golang:1.27.4 AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /utena ./cmd/utena

# gcr.io/distroless/static:nonroot
FROM gcr.io/distroless/static@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
LABEL org.opencontainers.image.source=https://github.com/eleonorayaya/utena
COPY --from=build /utena /usr/local/bin/utena
ENV UTENA_CONFIG=/tmp/utena/config.json \
    UTENA_LISTEN=0.0.0.0:8484
EXPOSE 8484
USER 65532:65532
ENTRYPOINT ["/usr/local/bin/utena", "server"]
