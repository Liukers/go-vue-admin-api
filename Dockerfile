# syntax=docker/dockerfile:1
# Go-Vue-Admin API 多阶段构建（compose 全栈部署见 docker-compose.yml）

# ---------- 构建阶段 ----------
FROM golang:1.25-alpine AS builder
WORKDIR /build

# 国内网络环境 Go 模块代理（Docker Hub/Proxy 拉取慢时尤其必要）
ENV GOPROXY=https://goproxy.cn,direct

# 先拷贝依赖清单单独下载：源码变更时复用依赖层缓存，加速重复构建
COPY go.mod go.sum ./
RUN go mod download

COPY . .
# CGO_ENABLED=0 静态编译（sqlite 驱动仅测试使用，生产 MySQL 无 CGO 需求）
RUN CGO_ENABLED=0 GOOS=linux go build -o /build/app main.go

# ---------- 运行阶段 ----------
FROM alpine:latest
# gettext 提供 envsubst（entrypoint 用它从模板生成 setting.yaml）；
# ca-certificates 供 HTTPS 出站；tzdata 供时区
RUN apk --no-cache add ca-certificates tzdata gettext

WORKDIR /app
COPY --from=builder /build/app ./app
COPY setting.docker.yaml ./setting.docker.yaml
COPY docker-entrypoint.sh ./docker-entrypoint.sh
RUN chmod +x ./docker-entrypoint.sh

EXPOSE 8080
ENTRYPOINT ["./docker-entrypoint.sh"]
