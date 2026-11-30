# syntax=docker/dockerfile:1

FROM golang:1.27-alpine AS builder
WORKDIR /workspace

RUN apk add --no-cache git ca-certificates

COPY pkg/go.mod pkg/go.sum ./pkg/
COPY product-service/go.mod product-service/go.sum ./product-service/
RUN cd product-service && go mod download

COPY pkg ./pkg
COPY product-service ./product-service

RUN cd product-service && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/worker ./cmd/worker

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app

COPY --from=builder /out/api /app/api
COPY --from=builder /out/worker /app/worker

EXPOSE 8082

USER nonroot:nonroot
ENTRYPOINT ["/app/api"]
