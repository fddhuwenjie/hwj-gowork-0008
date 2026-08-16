# 窑炉烧成曲线批次服务

本服务提供基于标准库 HTTP JSON 接口的窑炉烧成批次管理功能，支持登记窑炉、创建烧成批次、追加温度读数、结束批次以及查询峰值温度和超温区间。数据存储在内存中，线程安全，时钟可注入，便于测试。

## 功能特性

- 登记窑炉
- 创建烧成批次（运行中的同一窑炉不可重复创建）
- 追加带时间的温度读数（时间必须严格递增且不早于批次开始时间）
- 结束批次（计算并保存峰值温度和超温区间）
- 查询批次摘要（运行中实时计算，结束后返回保存结果）
- 线程安全内存存储
- 可注入时钟，便于单元测试

## 接口文档

详见 [docs/API.md](docs/API.md)。

## 构建与运行

```bash
# 构建
go build ./...

# 运行
./kiln-service
```

默认监听 `:8080`。

## 测试

```bash
# 普通测试
go test ./...

# 带竞态检测
go test -race ./...

# 静态检查
go vet ./...
```

## 示例

```bash
# 创建窑炉
curl -X POST http://localhost:8080/kilns -H "Content-Type: application/json" -d '{"name":"一号窑炉"}'

# 创建批次（假设窑炉 ID 为 kiln-1）
curl -X POST http://localhost:8080/kilns/kiln-1/batches -H "Content-Type: application/json" -d '{"setpoint_limit":1200}'

# 追加读数（假设批次 ID 为 batch-1）
curl -X POST http://localhost:8080/batches/batch-1/readings -H "Content-Type: application/json" -d '{"time":"2024-01-01T00:00:00Z","temperature":1100}'

# 结束批次
curl -X POST http://localhost:8080/batches/batch-1/end

# 查询摘要
curl http://localhost:8080/batches/batch-1/summary
```

## 部署

项目兼容 `linux/amd64` 与 `linux/arm64`，可使用提供的 Dockerfile 构建镜像。相关构建脚本（`build_docker.sh`、`build_benzhi_docker.sh`）及 BENZHI 文档已包含在仓库中。
