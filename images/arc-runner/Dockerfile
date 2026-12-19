# syntax=docker/dockerfile:1

# The runner image for CI jobs on a self-hosted runner scale set: GitHub's runner image plus gcc (cgo, -race), git, the
# Go version of go.mod in the layout actions/setup-go looks for, task, golangci-lint, and go.mod's modules.
# Build from the repository root, with GO_VERSION set to the go line of go.mod (.github/ci/arc-runner-tag.sh prints it):
#   docker build -f images/arc-runner/Dockerfile --build-arg GO_VERSION=1.27.4 .
# The workflow .github/workflows/arc-runner-image.yml builds and publishes it.

ARG GO_VERSION

# Stage 1: the Go toolchain, the two binaries and the module downloads
FROM docker.io/golang:${GO_VERSION} AS build

ARG GO_VERSION
# The image's own Go builds everything, and never fetches another toolchain
ENV GOTOOLCHAIN=local

# Go in setup-go's tool-cache layout: <tool>/<version>/x64 holds the toolchain, and x64.complete next to it marks the
# install as finished, so setup-go uses it and skips the download
RUN mkdir -p /toolcache/go/${GO_VERSION} \
    && cp -a /usr/local/go /toolcache/go/${GO_VERSION}/x64 \
    && touch /toolcache/go/${GO_VERSION}/x64.complete

# Statically linked, so they run on whatever libc the runner base has.
# Same pin as .github/workflows/ci.yml and the root Dockerfile; change all together
RUN CGO_ENABLED=0 GOBIN=/out GOMODCACHE=/tmp/task-mod go install github.com/go-task/task/v3/cmd/task@v3.54.0

WORKDIR /src
COPY go.mod go.sum ./
COPY tools/go.mod tools/go.sum tools/

# golangci-lint at the version tools/go.mod pins (the one `go tool -modfile=tools/go.mod` runs)
RUN CGO_ENABLED=0 go build -modfile=tools/go.mod -o /out/golangci-lint github.com/golangci/golangci-lint/v2/cmd/golangci-lint

# main's modules, for go.mod and tools/go.mod. Only the download cache is shipped: it is a module proxy on disk
RUN GOMODCACHE=/opt/gomod go mod download \
    && GOMODCACHE=/opt/gomod go mod download -modfile=tools/go.mod \
    && chmod -R go-w /opt/gomod

# Stage 2: the runner image
FROM ghcr.io/actions/actions-runner:2.339.1

ARG GO_VERSION

USER root

# git, perl and bash are no-ops if the base has them. utena's tests run git, and run internal/workspace/merge.pl, which
# needs JSON::PP: the full perl package has it, perl-base does not. Jobs also need bash and a POSIX sh
RUN apt-get update \
    && apt-get install -y --no-install-recommends build-essential git perl bash ca-certificates \
    && rm -rf /var/lib/apt/lists/* \
    && mkdir -p /opt/hostedtoolcache \
    && chown runner:runner /opt/hostedtoolcache

# Owned by the runner user and writable, so a branch that bumps the Go version installs next to this one
COPY --from=build --chown=runner:runner /toolcache /opt/hostedtoolcache
COPY --from=build /out/task /out/golangci-lint /usr/local/bin/
# Read-only: it serves main's modules to every job, and a branch's own modules go to the job's GOMODCACHE
COPY --from=build /opt/gomod/cache/download /opt/gomod/cache/download

ENV RUNNER_TOOL_CACHE=/opt/hostedtoolcache \
    AGENT_TOOLSDIRECTORY=/opt/hostedtoolcache \
    GOPROXY=file:///opt/gomod/cache/download,https://proxy.golang.org \
    PATH=/opt/hostedtoolcache/go/${GO_VERSION}/x64/bin:${PATH}

USER runner
