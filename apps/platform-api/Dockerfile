FROM golang:1.25.3 AS builder
WORKDIR /src
COPY operator/go.mod operator/go.sum ./operator/
COPY apps/platform-api/go.mod apps/platform-api/go.sum ./apps/platform-api/
RUN cd apps/platform-api && go mod download
COPY operator/api ./operator/api
COPY apps/platform-api ./apps/platform-api
RUN cd apps/platform-api && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /platform-api ./cmd/server
RUN cd apps/platform-api && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /platform-api-migrate ./cmd/migrate

FROM gcr.io/distroless/static:nonroot
COPY --from=builder /platform-api /platform-api
COPY --from=builder /platform-api-migrate /platform-api-migrate
USER 65532:65532
ENTRYPOINT ["/platform-api"]
