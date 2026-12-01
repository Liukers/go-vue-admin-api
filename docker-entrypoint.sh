#!/bin/sh
# API 容器入口：从模板生成配置 → 幂等迁移 → 启动服务
# 配置注入方案：setting.docker.yaml 中的 ${VAR} 占位符由 compose 注入的环境变量
# 经 envsubst 替换生成 setting.yaml（应用只认 setting.yaml，无环境变量覆盖机制）
set -e

# 只替换显式列出的变量，避免误伤 yaml 中其他 $ 内容
envsubst '$MYSQL_ROOT_PASSWORD $JWT_SIGNING_KEY' \
  < /app/setting.docker.yaml > /app/setting.yaml

# 幂等迁移（建表/种子/索引降级），可随容器每次启动安全重复执行；
# MySQL 就绪由 compose 的 depends_on: service_healthy 保证
./app -db

exec ./app
