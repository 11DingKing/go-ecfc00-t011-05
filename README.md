# 保护区巡护任务协同调度平台

Nature Reserve Patrol Task Collaborative Scheduling Platform — a Go backend that manages
daily patrol task decomposition, officer assignment, equipment checkout, real-time
trajectory tracking, anomaly event reporting with two-hour escalation, and station-chief
acceptance based on trajectory coverage.

## 业务流程

1. **调度员** 将管护网格拆解为巡护任务单并指派给巡护员
2. **巡护员** 领取任务后扫码签到、核验装备（对讲机、定位终端、扑火工具），沿路线巡护并回传轨迹
3. 巡护途中发现盗猎、盗伐、火情等异常时填报事件单并附现场照片
4. **管理站** 在事件上报后两小时内派员复核处置，处置结论回填后方可关闭事件
5. 巡护结束后巡护员归还装备并提交巡护记录
6. **站长** 依据轨迹覆盖率（≥80%）与记录完整性验收归档

## 并发与恢复

- 同一网格同一时段仅允许一名巡护员在岗，并发指派时先提交者生效
- 同一巡护员不得同时领取两个未完结任务
- 轨迹覆盖率低于 80% 不予验收
- 未归还装备不得再次领用
- 超过两小时未响应的事件自动升级至管理局并发送短信催办
- 无信号区轨迹在终端本地缓存，恢复信号后自动补传，补传失败持续重试

## 启动方式

```bash
go run ./cmd/server
```

默认监听端口 **56713**。可通过环境变量或 `config.json` 调整配置：

| 环境变量 | 默认值 | 说明 |
|---------|--------|------|
| `PORT` | `56713` | 监听端口 |
| `DATA_PATH` | (空) | 数据快照文件路径，为空则纯内存 |
| `ESCALATION_TIMEOUT_MINUTES` | `120` | 事件升级超时（分钟） |
| `MIN_COVERAGE_PERCENT` | `80` | 最低轨迹覆盖率 |
| `WORKER_INTERVAL_SECONDS` | `30` | 后台任务轮询间隔 |

## 主要接口

### 网格与人员
- `POST /api/grids` — 创建管护网格
- `GET /api/grids` — 列出网格
- `POST /api/officers` — 创建巡护员
- `GET /api/officers` — 列出巡护员

### 巡护任务
- `POST /api/tasks` — 创建任务单（draft）
- `GET /api/tasks` — 列出任务
- `GET /api/tasks/{id}` — 查看任务详情
- `POST /api/tasks/{id}/assign` — 指派给巡护员
- `POST /api/tasks/{id}/check-in` — 扫码签到 + 核验装备
- `POST /api/tasks/{id}/trajectory` — 上传轨迹点（幂等）
- `POST /api/tasks/{id}/return-equipment` — 归还装备
- `POST /api/tasks/{id}/submit` — 提交巡护记录
- `POST /api/tasks/{id}/accept` — 验收（需覆盖率 ≥80%）
- `POST /api/tasks/{id}/reject` — 驳回（退回巡护中）
- `POST /api/tasks/{id}/archive` — 归档
- `POST /api/tasks/{id}/cancel` — 取消任务
- `GET /api/tasks/{id}/events` — 查看任务关联事件

### 异常事件
- `POST /api/events` — 上报事件
- `GET /api/events` — 列出事件
- `GET /api/events/{id}` — 查看事件
- `POST /api/events/{id}/review` — 开始复核
- `POST /api/events/{id}/conclusion` — 填写处置结论
- `POST /api/events/{id}/close` — 关闭事件

### 健康检查
- `GET /api/health` — 健康检查

## 测试方法

```bash
go fmt ./...
go mod tidy
go mod verify
go list -mod=readonly -m all
go build ./...
go test -timeout=120s -count=1 ./...
```

## Docker

```bash
docker build -t patrol-server .
docker run -p 56713:56713 patrol-server
```

支持多架构构建：

```bash
docker buildx build --platform linux/amd64,linux/arm64 -t patrol-server .
```
