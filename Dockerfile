# Builds the Hub services and the contract tools. Pick one with --target
# gateway, admin, hub-dev-gateway or hub-conformance.

# Build stages run on the builder's platform and cross-compile, so images
# for other architectures do not emulate the compilers.
FROM --platform=$BUILDPLATFORM node:24-bookworm-slim AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.26-bookworm AS go
ARG TARGETOS TARGETARCH
ENV CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
RUN go build -trimpath -ldflags="-s -w" -o /out/gateway ./cmd/gateway \
 && go build -trimpath -ldflags="-s -w" -o /out/admin ./cmd/admin \
 && go build -trimpath -ldflags="-s -w" -o /out/hub-dev-gateway ./cmd/hub-dev-gateway \
 && go build -trimpath -ldflags="-s -w" -o /out/hub-conformance ./cmd/hub-conformance

FROM gcr.io/distroless/static-debian12:nonroot AS gateway
COPY --from=go /out/gateway /usr/local/bin/gateway
# 18000 is public; 18002 serves the authorization API inside the cluster.
EXPOSE 18000 18002
USER 65532:65532
ENTRYPOINT ["/usr/local/bin/gateway"]
CMD ["serve"]

FROM gcr.io/distroless/static-debian12:nonroot AS admin
COPY --from=go /out/admin /usr/local/bin/admin
COPY --from=web /src/web/dist /srv/web
ENV HUB_WEB_DIR=/srv/web
EXPOSE 18001
USER 65532:65532
ENTRYPOINT ["/usr/local/bin/admin"]
CMD ["serve"]

# The local stand-in for the Hub, for developing a system.
FROM gcr.io/distroless/static-debian12:nonroot AS hub-dev-gateway
COPY --from=go /out/hub-dev-gateway /usr/local/bin/hub-dev-gateway
EXPOSE 18400 18402
USER 65532:65532
ENTRYPOINT ["/usr/local/bin/hub-dev-gateway"]

# The conformance suite pipelines run against a system.
FROM gcr.io/distroless/static-debian12:nonroot AS hub-conformance
COPY --from=go /out/hub-conformance /usr/local/bin/hub-conformance
EXPOSE 18402
USER 65532:65532
ENTRYPOINT ["/usr/local/bin/hub-conformance"]
