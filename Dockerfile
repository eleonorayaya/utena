# syntax=docker/dockerfile:1

# Stage 1: Build
FROM docker.io/golang:1.27.4-alpine3.24 AS builder

# Same pin as .github/actions/setup-go-task and images/arc-runner/Dockerfile; change all together
RUN go install github.com/go-task/task/v3/cmd/task@v3.54.0

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN --mount=type=cache,target=/root/.cache/go-build task build

# Stage 2: bd, the work tracker the sidecar (utena server bd) runs. The upstream release
# binaries link glibc and do not run on Alpine, so build the pinned version
# here; `go install` checks the module against the Go checksum database.
FROM docker.io/golang:1.27.4-alpine3.24 AS bd

ARG BD_VERSION=1.3.4

RUN apk add --no-cache build-base git icu-dev \
    && CGO_ENABLED=1 GOBIN=/out go install -ldflags='-s -w' github.com/steveyegge/beads/cmd/bd@v${BD_VERSION}

# Stage 3: Runtime
FROM docker.io/alpine:3.24

ENV UTENA_LISTEN=0.0.0.0:8484
ENV UTENA_WORK_DIR=/srv/utena/work
ENV UTENA_ARTIFACTS_DIR=/srv/utena/artifacts

RUN apk add --no-cache ca-certificates git icu-libs

COPY --from=bd /out/bd /usr/local/bin/bd
COPY --from=builder /app/out/utena /bin/utena

ENTRYPOINT ["/bin/utena", "server"]
