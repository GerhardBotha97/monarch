FROM golang:1.27.5-alpine AS build

WORKDIR /src
COPY apps/gateway/go.mod apps/gateway/go.sum ./
RUN go mod download

COPY apps/gateway/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/gateway ./cmd/gateway \
    && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate \
    && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/worker ./cmd/worker \
    && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/lab ./cmd/lab

FROM alpine:3.22

RUN apk add --no-cache ca-certificates docker-cli \
    && addgroup -S monarch \
    && adduser -S -G monarch -h /app monarch

WORKDIR /app
COPY --from=build /out/gateway /app/gateway
COPY --from=build /out/migrate /app/migrate
COPY --from=build /out/worker /app/worker
COPY --from=build /out/lab /app/lab
COPY database/migrations /migrations
COPY integrations/manifests /manifests

USER monarch
EXPOSE 8080

ENTRYPOINT ["/app/gateway"]
