# Builds both Hub services. Pick one with --target gateway or --target admin.

FROM node:24-bookworm-slim AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.26-bookworm AS go
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/gateway ./cmd/gateway \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/admin ./cmd/admin

FROM gcr.io/distroless/static-debian12:nonroot AS gateway
COPY --from=go /out/gateway /usr/local/bin/gateway
EXPOSE 18000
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
