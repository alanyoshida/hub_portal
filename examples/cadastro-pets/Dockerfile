# Build from the repository root:
#   docker build -f examples/cadastro-pets/Dockerfile -t cadastro-pets:dev .
FROM golang:1.26-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY internal/ internal/
COPY examples/cadastro-pets/ examples/cadastro-pets/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/cadastro-pets ./examples/cadastro-pets

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/cadastro-pets /usr/local/bin/cadastro-pets
EXPOSE 8080
USER 65532:65532
ENTRYPOINT ["/usr/local/bin/cadastro-pets"]
