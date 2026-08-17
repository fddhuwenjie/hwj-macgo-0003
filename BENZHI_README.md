# 本质评测环境说明

## 项目

- 项目编号：`hwj-macgo-0003`
- 项目名称：珊瑚苗圃移栽观察服务
- 项目说明：管理珊瑚苗入架、移栽状态转换、生长观察和样方存活风险的 Go HTTP 服务

## 固定环境

- Go toolchain：`go1.26.5`
- go.mod language version：`go 1.21`
- GOTOOLCHAIN：`local`
- 支持平台：`linux/amd64`、`linux/arm64`
- Docker 基础镜像：`golang:1.26.5-bookworm`
- Docker manifest：`golang@sha256:53eeac89074db483fdf0ab3be1df32bf6e47562263d2d0d6baa7f26acb4957dd`

## 构建

```bash
./build_benzhi_docker.sh hwj-macgo-0003:benzhi-amd64 linux/amd64
./build_benzhi_docker.sh hwj-macgo-0003:benzhi-arm64 linux/arm64
```

## 运行

```bash
docker run --rm -it --network none hwj-macgo-0003:benzhi-amd64 bash
```

## 容器内验证

```bash
go version
go env GOTOOLCHAIN GOPROXY GOMODCACHE GOCACHE
go test ./...
go vet ./...
go build ./...
```

---

# 项目 README 同步内容

# 珊瑚苗圃移栽观察服务

本服务用于管理珊瑚苗圃中的珊瑚苗、苗圃架、海区样方、移栽任务和生长观察。支持珊瑚苗入架、定期观察、创建移栽任务、完成出架与入区确认，并查询样方存活率。

## 核心业务规则

- 珊瑚苗状态：`nursery`（苗圃待上架）→ `in_rack`（已上架）→ `in_transit`（移栽中）→ `transplanted`（已移栽入区）。
- 苗体物种和尺寸必须满足目标样方方案（物种一致，尺寸在范围内）。
- 同一珊瑚苗不能同时占用苗圃架和已完成移栽位置。
- 出架与入区是一次可回滚的状态转换：创建移栽任务时出架，完成移栽时入区；若入区失败可回滚恢复上架状态。
- 观察时间必须严格递增，死亡记录不可被后续普通读数恢复（死亡为终态）。
- 样方存活率按最近有效观察和初始移栽数量计算，并按存活率降序、样方名称升序稳定排序。

## 项目结构

```
.
├── cmd/server/          # HTTP 服务入口
├── internal/domain/     # 领域模型、存储接口、时钟接口
├── internal/storage/    # 线程安全内存存储实现
├── internal/service/    # 业务逻辑层
├── internal/httpapi/    # HTTP JSON API
├── go.mod
└── README.md
```

## 运行方式

```bash
go run ./cmd/server
```

服务默认监听 `:8080`。

## API 说明

所有请求和响应均为 JSON 格式。

### 创建珊瑚苗

`POST /corals`

请求体：

```json
{
  "species": "Acropora",
  "size_cm": 12.5
}
```

响应：`201 Created`，返回珊瑚苗对象。

### 获取珊瑚苗

`GET /corals/{id}`

### 创建苗圃架

`POST /racks`

请求体：

```json
{
  "name": "Rack-A",
  "capacity": 10
}
```

### 创建海区样方

`POST /quadrats`

请求体：

```json
{
  "name": "Quadrat-1",
  "target_species": "Acropora",
  "min_size_cm": 10.0,
  "max_size_cm": 15.0
}
```

### 珊瑚苗入架

`POST /corals/{id}/rack`

请求体：

```json
{
  "rack_id": "rack-uuid"
}
```

### 创建移栽任务

`POST /tasks`

请求体：

```json
{
  "coral_id": "coral-uuid",
  "target_quadrat_id": "quadrat-uuid"
}
```

### 完成移栽（出架+入区）

`POST /tasks/{id}/complete`

### 回滚移栽

`POST /tasks/{id}/rollback`

请求体：

```json
{
  "reason": "入区失败"
}
```

### 添加观察记录

`POST /corals/{id}/observations`

请求体：

```json
{
  "observer": "张工",
  "length_cm": 13.2,
  "health": "alive",
  "observed_at": "2024-01-01T10:00:00Z",
  "notes": "生长良好"
}
```

### 查询样方存活率

`GET /quadrats/survival-rate`

响应示例：

```json
[
  {
    "quadrat_id": "q1",
    "name": "样方1",
    "alive_count": 8,
    "total_count": 10,
    "survival_rate": 80.0
  }
]
```

## 测试

```bash
go test ./...
go test -race ./...
```

## 容器化说明

Dockerfile 及构建脚本已提供，支持 linux/amd64 和 linux/arm64 构建，无需网络即可运行。
