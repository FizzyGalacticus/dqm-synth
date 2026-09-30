# The build stage runs on the build machine's own platform and cross-compiles
# for the target, so multi-arch builds don't need emulation. BUILDPLATFORM,
# TARGETOS and TARGETARCH are set by BuildKit; the defaults cover the legacy
# builder.
ARG BUILDPLATFORM=linux/amd64
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
WORKDIR /src

# Download modules in their own layer so code changes reuse the cache.
COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal

ARG TARGETOS=linux
ARG TARGETARCH=amd64
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" \
      -o /out/dqm-synth ./cmd/dqm-synth

# The binary embeds the UI, the fallback data and CA roots, so it needs
# nothing else at runtime.
FROM scratch
COPY --from=build /out/dqm-synth /dqm-synth
USER 65534:65534
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s CMD ["/dqm-synth", "-healthcheck"]
ENTRYPOINT ["/dqm-synth"]
