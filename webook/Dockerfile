# Stage 1: 编译 Go 二进制
FROM golang:1.25-alpine AS builder
WORKDIR /src

RUN apk add --no-cache git ca-certificates tzdata

COPY go.mod go.sum ./
RUN go mod download

COPY webook ./webook
ARG TARGETOS=linux
ARG TARGETARCH=amd64
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" -tags=k8s -o /out/webook ./webook

# Stage 2: 极简安全运行镜像（含 HTTPS 根证书与上海时区）
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata && \
    addgroup -S webook && adduser -S webook -G webook

ENV TZ=Asia/Shanghai
WORKDIR /app

COPY --from=builder /out/webook /app/webook
COPY webook/config /app/config

USER webook
EXPOSE 8080 8081
ENTRYPOINT ["/app/webook", "--config=/app/config/dev.yaml"]
