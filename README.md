# 数据库审计系统 (DB Audit System)

基于 eBPF 的无侵入式数据库审计系统，无需在容器内安装任何 Agent 即可监控 MySQL 和 PostgreSQL 的 SQL 执行。

## 功能特性

- **零侵入监控**：使用 eBPF 在内核态挂钩网络系统调用，无需修改被监控容器
- **多数据库支持**：支持 MySQL 和 PostgreSQL 协议解析
- **实时审计日志**：WebSocket 实时推送 SQL 执行日志
- **慢查询分析**：自动识别和统计慢查询
- **可视化面板**：包含实时日志流、查询类型分布、吞吐量趋势等图表
- **丰富的元数据**：记录 SQL 语句、执行时间、返回行数、客户端信息等

## 系统架构

```
┌───────────────────────────────────────────────────────────┐
│                     用户空间 (User Space)                  │
│  ┌───────────┐   ┌──────────────┐   ┌──────────────────┐  │
│  │ Web UI    │   │ HTTP/WS API  │   │ 协议解析引擎      │  │
│  │ (Vue.js)  │──▶│  (Gin)       │──▶│ (MySQL/PG Parser)│  │
│  └───────────┘   └──────────────┘   └──────────────────┘  │
│                            │                              │
│                            ▼                              │
│  ┌─────────────────────────────────────────────────────┐  │
│  │                 事件存储与统计模块                    │  │
│  │  (Event Store, Query Stats, Slow Query Tracking)    │  │
│  └─────────────────────────────────────────────────────┘  │
│                            │                              │
└────────────────────────────┼──────────────────────────────┘
                             │
┌────────────────────────────┼──────────────────────────────┐
│                        内核空间 (Kernel)                  │
│  ┌─────────────────────────────────────────────────────┐  │
│  │                eBPF 程序 (audit.bpf.c)              │  │
│  │  ┌───────────────────────────────────────────────┐  │  │
│  │  │  tracepoint: sys_enter_sendto/recvfrom        │  │  │
│  │  │  tracepoint: sys_enter_sendmsg/recvmsg        │  │  │
│  │  └───────────────────────────────────────────────┘  │  │
│  │                     │                                │  │
│  │                     ▼                                │  │
│  │  ┌───────────────────────────────────────────────┐  │  │
│  │  │       perf buffer (events map)                │  │  │
│  │  └───────────────────────────────────────────────┘  │  │
│  └─────────────────────────────────────────────────────┘  │
│                            │                              │
└────────────────────────────┼──────────────────────────────┘
                             │
                捕获 MySQL/PostgreSQL 网络流量
```

## 快速开始

### 前置要求

- Linux 内核版本 >= 5.10 (支持 BPF CO-RE)
- Go >= 1.21
- Node.js >= 18
- Clang/LLVM >= 14
- 内核头文件 (`linux-headers-$(uname -r)`)

### 方式一：使用模拟模式（推荐快速体验）

模拟模式会生成模拟的 SQL 事件数据，无需 eBPF 环境即可体验完整功能。

```bash
# 1. 启动后端（模拟模式）
cd backend
go run main.go --mode=simulate

# 2. 另开终端启动前端
cd frontend
npm install
npm run dev

# 3. 访问 http://localhost:3000
```

### 方式二：使用 eBPF 模式（真实流量捕获）

```bash
# 1. 安装依赖
sudo apt-get install -y clang llvm libbpf-dev libelf-dev linux-headers-$(uname -r)

# 2. 生成 eBPF 代码
cd backend
go generate ./...

# 3. 编译并运行（需要 root 权限）
go build -o db-audit .
sudo ./db-audit --mode=ebpf

# 4. 启动前端
cd ../frontend
npm install
npm run dev
```

### 方式三：使用 Docker

```bash
# 模拟模式
docker-compose up -d

# 访问 http://localhost:8080
```

## API 接口

### WebSocket 实时日志

```
GET /api/ws
```

连接后会实时推送 SQL 审计事件，历史数据会在连接建立时推送最近 100 条。

### REST API

| 方法 | 路径 | 说明 | 参数 |
|------|------|------|------|
| GET | `/api/events` | 获取审计日志列表 | `limit` (默认 100) |
| GET | `/api/stats` | 获取统计概览 | - |
| GET | `/api/query-stats` | 获取查询统计 | `limit` (默认 50) |
| GET | `/api/slow-queries` | 获取慢查询列表 | `limit` (默认 50) |

## 事件数据结构

```json
{
  "id": "1716171600000000000",
  "timestamp": "2024-05-20T10:00:00Z",
  "database_type": "mysql",
  "database": "app_db",
  "user": "app_user",
  "sql": "SELECT * FROM users WHERE id = 1",
  "query_type": "SELECT",
  "duration_ns": 1500000,
  "rows_affected": 0,
  "rows_returned": 1,
  "client_ip": "192.168.1.100",
  "client_port": 54321,
  "server_ip": "10.0.0.10",
  "server_port": 3306,
  "pid": 1234,
  "tid": 5678,
  "comm": "node",
  "status": "success",
  "error_message": ""
}
```

## 支持的 MySQL 命令

- `COM_QUERY` (0x03) - 普通查询
- `COM_STMT_PREPARE` (0x16) - 预处理语句
- `COM_STMT_EXECUTE` (0x17) - 执行预处理语句
- `COM_STMT_CLOSE` (0x19) - 关闭预处理语句

## 支持的 PostgreSQL 消息类型

- `Q` (Query) - 简单查询
- `P` (Parse) - 解析语句
- `B` (Bind) - 绑定参数
- `E` (Execute) - 执行语句
- `C` (CommandComplete) - 命令完成

## 命令行参数

| 参数 | 类型 | 默认值 | 说明 |
|------|------|--------|------|
| `--mode` | string | `simulate` | 运行模式: `ebpf` 或 `simulate` |
| `--addr` | string | `:8080` | HTTP 服务监听地址 |
| `--max-events` | int | `10000` | 最大存储事件数 |
| `--slow-threshold` | int64 | `1000000` | 慢查询阈值（纳秒，默认 1ms） |

## 前端功能

1. **实时日志流**
   - WebSocket 实时推送
   - 支持按数据库类型、查询类型筛选
   - SQL 关键字搜索
   - 新事件高亮显示

2. **慢查询分析**
   - 慢查询列表展示
   - 按执行时间排序
   - 执行时间超过 1s 标红，超过 100ms 标黄

3. **统计分析**
   - 总查询数、慢查询数、唯一查询数、错误数统计卡片
   - 查询类型分布饼图
   - 数据库分布饼图
   - 查询吞吐量趋势图
   - Top 10 耗时查询表格

## 安全说明

- eBPF 模式需要 root 权限
- 系统不会存储敏感的密码等认证信息
- 建议在受信任的网络环境中部署
- 可通过反向代理添加认证层

## 性能考虑

- eBPF 在内核态运行，开销极低
- 单个事件处理延迟 < 1μs
- 支持每秒数万条 SQL 的捕获能力
- 可通过 `--max-events` 调整内存使用

## 故障排查

### 问题：eBPF 程序加载失败

**原因**：内核不支持 BPF CO-RE 或缺少内核头文件

**解决**：
```bash
# 检查内核版本
uname -r

# 安装内核头文件
sudo apt-get install linux-headers-$(uname -r)

# 检查 BPF 支持
ls /sys/fs/bpf
```

### 问题：没有捕获到 SQL

**原因**：目标端口不是默认的 3306/5432

**解决**：修改 `backend/ebpf/audit.bpf.c` 中的 `is_db_port` 函数，添加你的端口。

## License

MIT License
