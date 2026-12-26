# SupportFlow AI 架构设计

> A3 已通过 DeepSeek 真实调用验收，A4 浏览器联调与 B4.1 本地验收使用模拟供应商。
> MVP、A1～A4、B1～B3 和 B4.1 已验收。迁移基线为 `000006`。[B4.2 Go CI](../README.md#go-ci-与覆盖率) 覆盖普通测试、竞态检查和三个命令构建。
> 更新日期为 2026-12-26。
> 业务规则以 [PRD.md](PRD.md) 为准，开发顺序见 [ROADMAP.md](ROADMAP.md)。

## B1 登录请求的执行路径

1. API 启动时创建一个 Redis 客户端，连接、读写、连接池等待和每次脚本调用的预算均为 1 秒。Redis 连接按需建立。客户端关闭命令重试，避免响应丢失时重放已执行的计数。
2. 只有登录 Handler 使用限流器。先对连接来源的规范化 IP 计数，再解析 JSON、校验和规范化邮箱，对账号计数。最后才调用登录服务查询 MySQL、比较 bcrypt 哈希和签发 JWT。未知账号使用相同额度。注册、JWT 鉴权与工单接口没有 Redis 依赖。
3. 每维执行一次 `EVAL`。脚本读取 `PTTL`；键不存在时用 `SET key 1 PX window` 同时创建计数与过期时间。未满额度时执行 `INCR` 保留原 TTL。达到阈值后只返回剩余毫秒；遇到缺失 TTL 的旧键用 `PEXPIRE` 修复。每个脚本在 Redis 内原子执行，两个维度独立，账号超限仍消耗已经获准的 IP 额度。成功登录也保留额度。错误响应统一含 code、message、request_id。
4. 窗口边界前后分别可能放行接近一个窗口的额度，短时间突发可接近两倍阈值。账号共享配额也意味着一人反复尝试会暂时影响该账号的其他使用者。脚本报错、超时或状态未知均使本次登录返回 503；恢复连接后后续登录可以正常检查。healthz 只检查存活，readyz 检查 MySQL。容器内 Redis 仅保存易失状态。
5. IP 配额放行、邮箱通过注册同款校验后，使用应用已有 MySQL 连接池执行一次参数化标量查询，以 `WEIGHT_STRING(CONVERT(? USING utf8mb4) COLLATE utf8mb4_0900_ai_ci)` 取得排序权重。该查询不读取用户表。权重经 SHA-256 摘要后成为账号键的一部分。已注册、未注册以及刚刚注册的地址都遵守同一规则。账号额度耗尽时仍需一次标量查询，但省去用户行查询与 bcrypt；权重计算失败返回 503。该函数依赖数据库版本，升级 MySQL 或改动邮箱排序规则时应复验等价邮箱。更换键算法时需统一切换 API 实例，旧计数在原窗口内过期。

Redis 容器的 ACL 生成与服务均以 redis 用户运行。启动脚本在 /data/login-acl 内以私有权限写临时文件，并通过同目录重命名替换 ACL。隔离验收脚本检查停止、启动的是同一个 Redis 容器，且恢复后 API 启动时间保持一致。

**代理边界。** 宿主机直连默认只使用 TCP 对端；IPv4 映射 IPv6 地址还原为 IPv4。Compose 只信任专用网段中的 Nginx 单个地址，独立子网连接 web 与 api。Nginx 用自己的 TCP 对端覆盖 X-Forwarded-For，移除 X-Real-IP。Gin 只在可信对端上读取 X-Forwarded-For。Docker Desktop 端口转发、NAT、代理或共享出口可能让多个用户共用同一来源配额。Vite 也覆盖转发头，宿主机 API 默认把 Vite 视为一个来源。若显式信任回环地址，该机器上所有能从该地址连接 API 的进程都在信任边界内。

## 1. 单体架构与执行流程

```text
HTTP 客户端 / Vue 工作台（Vite 或 Nginx 同源代理）
        ↓
Gin 路由与中间件（请求 ID、日志、认证、粗粒度角色检查）
        ↓
Handler（解析输入、参数校验、调用服务、映射 HTTP 响应）
        ↓
Service（数据权限、状态规则、事务边界）
        ↓
Repository（使用 GORM 查询与更新）
        ↓
MySQL

阶段二：Service → AI HTTP 客户端 → 模型 API
阶段三：登录入口 → Redis 限流
```

采用单进程、单数据库的单体应用。不引入微服务、领域事件总线或通用 CRUD 框架。

以客服认领为例：中间件验证身份并加载当前角色 → Handler 解析工单 ID → Service 开启事务 → Repository 锁定工单行 → Service 校验未分配状态 → 更新负责人和状态 → 写入事件 → 提交事务 → 返回结果。Handler 不直接组织复杂业务或数据库事务。

## 2. 技术默认方案

| 项目 | 方案 | 原因 |
| --- | --- | --- |
| Web 框架 | Go + Gin | 延续已有学习路径，练习路由、中间件和参数绑定 |
| 数据库 | MySQL 8.4 LTS，InnoDB，utf8mb4 | 学习关系模型、事务、行锁和索引 |
| ORM | GORM 常规 API | 常见 Go 实践，便于结合 SQL 理解查询 |
| 配置 | 环境变量与 `.env.example` | 依赖少，适合本地和容器运行 |
| 依赖组装 | `main` 手动构造 | 依赖关系可见，不引入依赖注入框架 |
| 日志 | 标准库 `log/slog` | 足够支持结构化日志 |
| 密码 | bcrypt | 使用成熟密码哈希方案，不自制加密算法 |
| JWT | HS256，访问令牌 2 小时 | 单体场景简单，固定校验算法与有效期 |
| 数据库迁移 | 编号 SQL + 项目内 `cmd/migrate` CLI（官方 golang-migrate 引擎） | 空库可重建，变更可审阅，可验证升级路径 |
| 运行 | Docker Compose | 编排 MySQL、Redis、API 和 Web，按需启用迁移工具与模型模拟器 |
| 测试 | `testing`、`httptest`、MySQL、Redis、浏览器 | 分别验证业务规则、HTTP 接口、事务、限流和三角色交互 |

初始化时核验并锁定 Go 与依赖的兼容版本，不使用浮动的镜像 `latest` 标签作为可复现交付方式。

API 通过 `go-redis` 执行限流脚本，通过标准库 `net/http` 调用模型。迁移由独立 CLI 执行。`/healthz` 只表示进程存活，`/readyz` 检查 MySQL 连接，均不验证迁移版本、Redis 或模型可用性。启动时需另用 `migrate version` 核对版本和 `dirty` 标记。

## 3. 目录结构与职责

M10 的 Dockerfile 使用官方 Go 1.27 Alpine 镜像和精简 Alpine 运行镜像，两者都以镜像摘要固定。先复制 go.mod、go.sum 下载依赖，再复制编译所需的包，复用 BuildKit 编译缓存。构建阶段生成 Linux 的 api、migrate 和 admin。运行阶段的 api target 仅复制 API 二进制，tools target 复制两个命令和完整的 SQL 迁移目录。两个运行镜像都以 UID/GID 65532 执行，工作目录为 `/app`。构建输入由 .dockerignore 的允许清单限定。

Compose 使用默认项目网络提供服务名解析。API 和工具通过 `mysql:3306` 连接数据库，宿主机 Go 进程则通过 `127.0.0.1:DB_PORT` 连接。API 端口从宿主机的 PORT 映射到容器 8080，MySQL 和 API 只在宿主机回环地址发布。MySQL 的健康检查使用应用数据库账号执行 SQL。API 等待 MySQL healthy 后启动，容器内的 wget 再访问 `/readyz` 验证 HTTP 与数据库连接。迁移在启动 API 前用 tools profile 显式执行；同一工具镜像通过覆盖入口运行 admin。命名卷按 Compose 项目隔离，演示、宿主机开发与集成测试的配置方法见[项目首页](../README.md)。

```text
cmd/
  api/                 # HTTP 服务入口，加载配置与手动组装依赖
  migrate/             # 显式运行 SQL 迁移的独立命令
  admin/               # 管理员、客服初始化命令
internal/
  config/              # 环境变量读取与校验
  handler/             # HTTP 参数与响应映射
  service/             # 权限、状态、事务等业务逻辑
  repository/          # GORM 查询与更新
  model/               # 数据库模型与业务常量
  dto/                 # 请求、响应结构
  middleware/          # 认证、请求 ID、请求日志
  router/              # 路由注册
  database/            # 数据库连接、连接池
  auth/                # JWT 签发与解析，密码校验在 service 层
  ai/                  # 模型 HTTP 客户端与结构化建议校验
  ratelimit/           # Redis 登录限流
migrations/            # 编号 SQL up/down 迁移
tests/integration/     # 真实 MySQL、Redis 与 API 集成测试
scripts/               # 演示脚本、模拟供应商、隔离环境回归
docs/
  PRD.md
  ARCHITECTURE.md
  ROADMAP.md
web/                   # Vue 3、Element Plus、Router、Pinia 与 Axios
```

根目录包含 `go.mod`、`go.sum`、README、Dockerfile、Compose 配置和 `.env.example`。`scripts/demo-mvp.ps1` 通过公开 HTTP 接口演示 MVP，`scripts/run-go.ps1` 支持宿主机开发。

规则：

- Handler 不暴露 GORM 模型，使用 DTO 避免密码哈希或内部字段泄露。
- Service 接收 `context.Context`，不依赖 `gin.Context`。
- Repository 不决定业务权限，但按 Service 要求将归属条件加入查询。
- 接口由消费方按测试需求定义，不给每个结构体机械创建接口。
- 事务内所有 Repository 操作必须使用同一 `*gorm.DB` 事务连接；禁止事务中混用全局连接。
- 不引入 `BaseService`、通用 CRUD、无实际复用需求的 `pkg` 或大型配置框架。

## 4. 数据模型

### 4.1 通用约定

- 主键为自增 `BIGINT UNSIGNED`。
- 数据库、连接会话及应用时间统一 UTC，时间列使用 `DATETIME(6)`；API 输出 RFC 3339。
- 不采用软删除，不提供业务删除接口。
- 字符串枚举使用 `VARCHAR`，迁移建立有限值约束，Service 同步校验。
- 外键采用限制删除，不级联删除业务记录。
- `users`、`tickets` 包含 `created_at/updated_at`；消息、事件为不可变记录，仅有 `created_at`。

### 4.2 核心四表

| 表 | 主要字段 | 约束 |
| --- | --- | --- |
| `users` | `id`、`email VARCHAR(254)`、`password_hash VARCHAR(255)`、`display_name VARCHAR(64)`、`role VARCHAR(16)`、时间字段 | 邮箱唯一，角色仅 `user/agent/admin` |
| `tickets` | `id`、`requester_id`、可空 `assignee_id`、`title VARCHAR(120)`、`description TEXT`、`category VARCHAR(16)`、`priority VARCHAR(16)`、`status VARCHAR(16)`、时间字段 | 创建人必填；关联用户外键；默认分类 `general`、优先级 `normal`、状态 `open` |
| `ticket_messages` | `id`、`ticket_id`、`author_id`、`content TEXT`、`created_at` | 关联工单和作者，不可编辑或删除 |
| `ticket_events` | `id`、`ticket_id`、`actor_id`、`event_type VARCHAR(32)`、`metadata JSON`、`created_at` | 关联工单和操作者；metadata 不保存密码、令牌或重复正文 |

关系为：用户一对多提交工单、客服一对多负责工单、工单一对多消息和事件。

数据库约束基础引用和枚举，Service 保证创建人为普通用户、负责人为客服等跨表业务规则。`open` 必须无负责人，其余状态必须有负责人。

事件类型：`created/message_added/claimed/assigned/reassigned/priority_changed/resolved/reopened/closed`。metadata 保存本事件所需的前后状态、前后负责人、前后优先级或消息 ID，不能变成无约束的请求体备份。

初始索引：

- `users(email)`：唯一约束和登录查询。
- `tickets(requester_id, created_at, id)`：用户列表。
- `tickets(assignee_id, status, created_at, id)`：客服及负责人筛选。
- `tickets(status, assignee_id, created_at, id)`：未分配队列。
- `ticket_messages(ticket_id, id)`、`ticket_events(ticket_id, id)`：有序分页。

版本 6 新增 `idx_ticket_created(created_at,id)`，服务无负责人约束的时间倒序首页。`id DESC` 在同一时间戳内稳定排序。保留已有三个索引，用户归属、客服归属、队列的可见条件和列表投影保持原语义。

管理员统计复用 JWT 身份和管理员路由组。Handler 校验参数，Service 校验角色、分类与筛选冲突，Repository 与列表共享 WHERE 构造，执行一条 `SELECT status, COUNT(*) AS n FROM tickets … GROUP BY status`。聚合只访问工单表，DTO 对缺失状态补零并求和。页面按角色、分类、负责人、刷新序号标记请求范围，只应用当前范围的结果。

不同规模的执行计划、回表和深分页成本见 [B2 性能分析](B2-PERFORMANCE.md)。

### 4.3 迁移策略

从 M2 起使用编号迁移。M2 先建立连接和迁移流程，M3 新增用户表，M6 新增工单与事件表，M8 新增消息表，A2 新增 AI 记录表，B2 的 `000006` 新增工单时间索引。

迁移显式执行，不在服务启动时运行 `AutoMigrate`。服务的 readiness 检查数据库连接，迁移是否成功由部署步骤单独验证。正常开发通过新增迁移演进，不改写已经应用的迁移文件。down 迁移可能丢数据，只用于明确指定的开发或测试环境，不在运行流程中自动回滚数据库。

M2 实现选择：`go run ./cmd/migrate up|version` 从环境读取数据库配置，避免在命令行拼接含密码的 DSN。该 CLI 只封装官方 golang-migrate 引擎，不自行实现版本管理。基线编号 000001 的 up/down 均为 `SELECT 1`，仅建立迁移版本；不提前建业务表。

000002 建立 users 表。users.email 继承 `utf8mb4_0900_ai_ci`，唯一比较不区分大小写及重音。role 使用二进制排序规则和 CHECK。GORM NowFunc 返回 UTC 时间。

000003 建立 tickets 和 ticket_events。TicketService.Create 在事务回调内通过绑定同一 tx 的 Repository 插入工单和 created 事件。事件的 metadata 仅记录初始状态。ticketScope 将当前身份转为 requester_id 或 assignee_id 条件，管理员可查询全部。详情与事件使用相同归属条件，事件的 COUNT 和分页读取还以可见工单 ID 子查询限定范围。队列单独查询 open 且 assignee_id IS NULL 的五个摘要字段。普通列表省略正文，详情包含正文。

GORM 以 MySQL 8.4 为目标创建底层 `database/sql` 连接池，跳过隐式版本查询和自动 Ping，主入口执行初次限时 Ping。配置缺失时拒绝启动；数据库暂不可达只记录警告并继续提供 HTTP 服务，以便 `/healthz` 保持独立，`/readyz` 每次重新 Ping，最长 2 秒。驱动连接、读写超时默认 3 秒；连接池默认最大 10、空闲 5、生命周期 30 分钟。连接使用 UTC 和 utf8mb4，不向响应或日志打印 DSN。API 连接不允许多语句，迁移单独使用允许多语句的连接池。

## 5. 安全与一致性

### 5.1 身份认证

- 邮箱去除首尾空白并统一小写，注册和登录遵循同一规则。
- 密码不 trim；长度限定为 8～72 字节，使用 bcrypt 哈希和比较。不能仅用前端校验或按字符数替代字节校验。
- JWT_SECRET 从环境变量读取，至少 32 字节，不使用默认演示密钥；缺失或不足时 API 拒绝启动。迁移 CLI 不读取 JWT 配置。
- `internal/auth` 使用 golang-jwt/jwt/v5 v5.3.1，仅允许 HS256。签发固定 2 小时的 sub/iat/exp；验证签名、必填过期/签发时间、未来签发时间、exp 晚于 iat，以及规范十进制正整数 sub（uint64 用户 ID）。令牌不含邮箱、角色或敏感信息。
- 每次认证后从数据库读取用户及当前角色，不相信请求体角色或令牌中的旧角色。
- 登录失败不区分邮箱不存在和密码错误，统一 401；初始化登录 Service 时生成默认成本 dummy bcrypt hash，缺失账号也执行比较以减少耗时差。数据库查询故障与损坏的存储哈希返回安全 500，不伪装成凭据错误。
- MVP 无刷新令牌、服务端注销或黑名单；客户端退出清除令牌，已签发令牌仍可使用至过期。
- 请求日志不记录 Authorization、密码、工单正文或模型 API Key。

M4 实际调用流程：ShouldBindJSON → Login Service（共享邮箱规范化）→ Users.FindByEmail → bcrypt.CompareHashAndPassword → JWT.Issue → 安全令牌 DTO。GET /users/me 使用认证中间件，解析唯一 Authorization Header 中的 Bearer Token → JWT.Validate → Users.FindByID → 将安全 UserResponse 放入 Gin Context → Me Handler 输出。已删除用户返回 401，当前用户/角色以数据库查询结果为准。所有数据库查询传递请求 context；错误包含 request_id。认证中间件用 AbortWithStatusJSON 中止失败请求，不影响公开注册和健康接口。M4 不实现 RBAC、刷新令牌或黑名单。

测试沿用已验证的空专用库与清理规则。JWT 使用固定时钟或构造时间声明验证过期，HTTP 测试覆盖签名/算法/用户/数据库错误，真实 MySQL 测试验证角色变更、删除测试用户及独立关闭 SQL 连接池后的错误语义。最新迁移仍为 2，原有迁移文件未改动。

### 5.2 授权与状态

具有数据库访问权的操作者使用 CLI 初始化首个管理员或恢复工作人员访问。M5.1 增加受保护的 HTTP 入口，复用 main 已注入的 Registration。Authenticate 通过 JWT 和数据库加载当前身份，RequireRole(admin) 检查其当前角色，再由 Handler 处理创建请求。公开 Register 固定使用 user。CLI 与管理员 API 共用 CreateStaff、bcrypt、同一 Repository 的 INSERT 和邮箱唯一约束。

POST /admin/staff 严格接受 email、password、display_name、role 四个字符串。成功插入后用 slog 记录 staff account created，业务字段为 request_id、actor_id、new_user_id 和 role。actor_id 来自 Gin Context，目标 ID 与角色来自创建结果。客户端收到 UserResponse。审计使用进程日志，与数据库插入并非同一事务。数据库沿用迁移版本 3。

管理员目录的路由顺序为 Authenticate → RequireRole(admin) → ListAgents。认证中间件按 JWT 的 sub 读取数据库当前身份，角色中间件从 Context 读取该结果。目录查询把 role=agent 条件同时用于 COUNT 和分页查询，按 id ASC 排序，仅选择安全字段。总数与列表是两条查询，并发增删时不保证同一快照。

中间件进行认证和粗粒度角色检查，Service 校验资源归属及状态。详情、消息、事件和后续 AI 记录接口必须复用同样的数据可见性规则，防止通过子资源绕过工单权限。

业务列表直接带归属条件，不先查询所有记录再在内存中过滤。管理员读取全部，客服读取自己负责的工单，普通用户读取自己提交的工单；客服队列使用独立摘要 DTO。

### 5.3 事务与并发

M9 的四个动作由 Service 中的 `transitions` 定义。每条规则列出可执行的角色、必需的初始状态、目标状态和事件类型。路由从规则取得角色列表，设置 `RequireRole`。具体动作由服务端路由选定。请求体只为优先级动作提供 `normal` 或 `high`。

`ApplyAction` 在同一个事务中依次锁定工单、读取并锁定操作者当前角色、校验角色和归属、校验初始状态。对不可见工单返回 404，对可见工单上的非法状态转换返回 409。角色、归属和状态均通过后，同值优先级直接返回已锁定的工单详情。其余情况只更新目标列，写入前后状态或优先级事件，读取数据库中的最新详情，提交后返回。M7 的转派、M8 的回复都采用相同的锁顺序，因此等待中的请求最终按前一个事务提交后的状态及负责人判权。

M8 的 `Reply` 和 M7 的转派共用 `Tickets.Transaction`、`Tickets.Lock`。回复先锁工单，再用共享锁读取作者当前角色，先判断归属，后判断状态。不可见工单统一返回 404，可见但已解决或已关闭返回 409。通过校验后，Service 使用同一个事务连接插入 `ticket_messages`，取得自增 ID，接着写入 `message_added`。事件 metadata 只有 `message_id`。两次 INSERT 一起提交，工单状态保留原值。

读取消息复用 `ticketScope`。父工单查询按创建人或负责人限定范围，管理员可以读取全部。可见性检查、消息计数和当前页都使用同一可重复读快照。消息查询通过可见工单 ID 子查询限制数据范围，按 `id ASC` 分页。空工单返回 200 和空数组，转派提交后发起的原客服请求返回 404。

M7 的两个动作共用 `Tickets.Transaction`。Service 按主键用 `SELECT ... FOR UPDATE` 锁定工单，再从数据库用共享锁读取操作者当前角色。管理员指定的目标也须在事务内确认为客服。持有这些锁期间，Service 根据工单当前状态决定动作，通过同一事务更新工单、插入事件并读取响应详情。回调返回错误时，GORM 回滚全部写入。处理中工单的目标已经是当前负责人时，直接返回锁定时的详情。

认领还有两种容易混淆的失败。为了区分同一队列项的并发竞争与访问早已归属他人的工单，认领事务使用 InnoDB 可重复读。一次对操作者角色的普通读取建立一致性快照，随后对工单的首次读取是加锁的当前读。如果锁释放时工单已归其他客服，Service 才检查事务起始快照中该工单是否对该客服出现在队列里。曾可见的竞争返回 409，起初已隐藏的工单返回 404。该快照仅用于选择错误码，写入依据始终是锁定后的状态及当前角色。

`claimed`、`assigned` 和 `reassigned` 的 metadata 只包含 `from_status`、`to_status`、`from_assignee_id` 和 `to_assignee_id`。事件的 `actor_id` 来自认证上下文。转派提交后，详情查询和事件查询使用最新的 `tickets.assignee_id` 判断客服可见性。

认领、分配、转派、优先级调整、回复和状态变化均锁定目标工单行，在同一事务中校验当前权限、状态、更新记录及写事件。创建工单与创建事件同样一起提交。

主要保证：

- 并发认领只成功一次；第二个事务读取已认领状态后返回 `409`。
- 转派和回复串行判权。转派提交前已获得锁的合法回复可以成功；转派提交后的原客服请求被拒绝。
- 回复和解决、关闭按获得工单锁的顺序处理，不产生已关闭后继续新增消息的情况。
- 事件写入失败导致整个事务回滚。
- 同值负责人或优先级更新成功但不写事件；其他重复状态动作返回 `409`。

遵循“先锁工单，再操作其消息和事件”的顺序；不在持有事务时调用外部模型。数据库临时故障不伪装成业务冲突，不进行无界重试。

## 6. API 端点与协议

业务接口前缀统一为 `/api/v1`，以下路径省略前缀。

| 阶段 | 方法与路径 | 访问与用途 |
| --- | --- | --- |
| MVP | `POST /auth/register` | 公开，创建普通用户 |
| MVP | `POST /auth/login` | 公开，返回访问令牌 |
| MVP | `GET /users/me` | 已登录，当前用户信息 |
| MVP | `GET /admin/agents` | 管理员，分页查询可分配客服 |
| MVP · M5.1 | `POST /admin/staff` | 当前管理员创建 agent 或 admin，返回 201 |
| MVP | `POST /tickets` | 普通用户，创建工单 |
| MVP | `GET /tickets` | 按当前角色查询可见工单 |
| MVP | `GET /tickets/queue` | 客服，未分配队列摘要 |
| MVP | `GET /tickets/:id` | 可见工单详情 |
| MVP | `GET /tickets/:id/messages` | 可见工单的消息分页 |
| MVP | `POST /tickets/:id/messages` | 所属用户或当前负责客服回复 |
| MVP | `GET /tickets/:id/events` | 可见工单的事件分页 |
| MVP | `POST /tickets/:id/claim` | 客服认领 |
| MVP | `PUT /tickets/:id/assignee` | 管理员首次分配或转派 |
| MVP | `PATCH /tickets/:id/priority` | 当前负责客服或管理员调整优先级 |
| MVP | `POST /tickets/:id/resolve` | 当前负责客服解决 |
| MVP | `POST /tickets/:id/reopen` | 所属用户重开 |
| MVP | `POST /tickets/:id/close` | 所属用户或管理员关闭 |
| AI | `POST /tickets/:id/ai-runs` | 当前负责客服触发一次分析 |
| AI | `GET /tickets/:id/ai-runs/:run_id` | 当前负责客服或管理员读取结果 |
| 增强 | `GET /admin/ticket-stats` | 管理员按状态查看基础计数 |

独立健康检查不加业务前缀：`GET /healthz` 检查进程存活；`GET /readyz` 检查数据库可用性，失败返回 `503`。M1 只提供存活检查，M2 增加就绪检查。

### 6.1 输入与输出

- 使用 JSON；Bearer Token 放在 `Authorization` 请求头。
- 注册接收 `email/password/display_name`；登录接收 `email/password`。
- 登录成功返回 `access_token/token_type/expires_in`。
- 创建工单接收 `title/description/category`，用户 ID、负责人、状态、优先级由服务端决定。
- 回复接收 `content`；分配接收 `assignee_id`；优先级更新接收 `priority`。
- 认领、解决、重开、关闭不接受客户端指定的目标状态或操作者。
- 成功创建用户、工单、消息返回 `201`；查询和其他成功动作返回 `200`，动作返回更新后的工单 DTO。
- 错误统一为 `{code, message, request_id}`；原始 SQL、堆栈和上游密钥不返回客户端。

### 6.2 校验与列表

- 标题 1～120 字符，描述 1～10000 字符，回复 1～5000 字符；拒绝全空白文本，按 Unicode 字符数校验，不按 UTF-8 字节数计算正文长度。
- 显示名 1～64 字符；邮箱长度不超过 254 字符且格式有效。
- 枚举非法、ID 非正整数、分页不合法均返回 `400`。
- 分页参数为 `page/page_size`，默认 1/20，`page_size` 最大 100；超出范围返回 `400`。
- 列表返回 `items/total/page/page_size`；空列表返回空数组。
- 工单列表支持 `status/category`；管理员另支持 `assignee_id`，查询未分配使用 `unassigned=true`；二者不可同时指定。
- 客服队列仅支持分类和分页，固定查询 `open` 且负责人为空。
- 工单按 `created_at DESC, id DESC` 排序，消息、事件按 `id ASC` 排序；相同时间通过 ID 保证顺序确定。MVP 使用偏移分页，不承诺并发插入下的跨页快照。
- 静态 `/tickets/queue` 与动态工单路由同时注册并测试，避免被错误解释为工单 ID。

### 6.3 错误语义

| HTTP 状态 | 语义 |
| --- | --- |
| `400` | 输入、枚举、分页或标识格式错误 |
| `401` | 未登录、令牌无效或过期、登录凭据错误 |
| `403` | 角色不能使用此操作，或对可见资源没有动作权限 |
| `404` | 工单或子资源不存在，或当前账号不可见 |
| `409` | 邮箱已存在、认领竞争失败或状态不满足动作条件 |
| `500` | 未预期内部错误 |
| `502/504` | AI 阶段的上游响应异常或超时 |
| `429/503` | 增强阶段限流触发或 Redis 不可用；就绪检查失败也使用 `503` |

先通过认证和角色入口检查，再校验工单可见性，最后校验动作和状态；不向无权读取工单的人泄露其当前状态。

## 7. 第二阶段 AI 设计

### 7.1 A1 模型通信

调用方显式加载 AI 配置并创建一个可复用的 `ai.Client`。基址去除末尾斜杠后只追加一次 `/chat/completions`，版本前缀由供应商决定。配置校验拒绝带凭据、查询参数或片段的 URL。远端必须使用 HTTPS 和系统 CA 校验；HTTP 仅供 localhost 或回环 IP 使用。

`Complete` 接受调用者的 Context 和有序文本消息（system、user、assistant）。客户端以 Bearer 凭据 POST JSON，发送 model 和 messages，通过子 Context 将建连、等待响应及读响应体纳入同一截止时间。每次只发一次非流式 POST，禁用重定向。成功响应最多读取 1 MiB，检查 `choices[0].message.content` 为非空白字符串，随后原样返回文本。`ParseSuggestion` 按字段逐项解析唯一 JSON 对象，拒绝重复、未知、缺失、类型错误和尾随数据。枚举及 Unicode 长度校验在持久化前完成。

| 错误情况 | 调用方判断 |
|---|---|
| 地址、密钥、模型或时长非法 | `errors.Is(err, config.ErrAIConfig)`，提示配置字段名 |
| 输入消息不符合约定 | `errors.Is(err, ai.ErrInput)` |
| 调用超时、调用方主动取消 | 分别匹配 `context.DeadlineExceeded`、`context.Canceled` |
| 建连、TLS 或响应体传输失败 | `errors.Is(err, ai.ErrNetwork)` |
| 上游返回非 2xx（含重定向） | `errors.As` 取得 `*ai.UpstreamError`，仅保留 StatusCode |
| 响应过大、非法 JSON 或 choices/message 结构损坏 | `errors.Is(err, ai.ErrResponse)` |
| 助手输出为空、非文本或建议 JSON 基础字段非法 | `errors.Is(err, ai.ErrOutput)` |

客户端关闭响应体，不记录提示词、认证头、原始响应或底层错误文本。API 镜像在构建时检查 Alpine CA 证书包可读。MVP 启动、数据库工具和 readiness 均独立于模型服务。

### 7.2 A2 调用与授权

1. POST 通过 JWT 和客服角色中间件后，在短事务内依次锁定工单及发起人当前角色。归属不符返回 404。自己的工单须为 `in_progress`，否则返回 409。AI 配置不可用时返回 503。
2. 在同一事务读取最近消息、生成输入摘要、插入 `running` 行。提交后归还数据库连接，再调用 A1 客户端。模型等待期间回复、转派和状态修改可继续执行。
3. 校验模型输出。用 `WHERE id = ? AND status = 'running'` 原子写入终态、UTC 完成时间及 JSON 结果或错误类别，要求恰好影响一行。终态写入及回读共同使用脱离请求取消信号、最长 3 秒的 Context。进程退出或数据库写入失败可能留下 `running` 记录；写入失败返回 500。
4. POST 返回之前和 GET 均使用同一个可见性查询，同时匹配工单 ID、运行 ID、当前数据库角色和当前负责人。转派后仍能保存原调用结果，原客服收到 404。状态变化不会影响仍有权限的历史读取。
5. POST 成功返回 201。已落库、仍可见的模型失败通过 HTTP `Location` 提供 GET 路径，错误体继续使用原有三个字段。网络、上游、响应格式、建议内容错误映射为 502，超时为 504，服务不可用为 503。调用方断开后记录 `canceled`，通常已无法送达 HTTP 响应。

这是同步接口，不引入后台队列或异步轮询任务框架。调用期间的记录用于审计与失败诊断，不提供恢复或重试任务 API。持久化更新失败时返回内部错误，不把未落库结果描述为已保存。

### 7.3 数据与输入快照

`ai_runs` 主要字段为：`id/ticket_id/requested_by/status/provider/model/input_snapshot_id/input_truncated/result/error_category/created_at/finished_at`。迁移 000005 创建外键和 `(ticket_id,id)` 索引。CHECK 将状态与可空字段绑定：运行中无结果、错误和完成时间；成功行有 JSON 对象；失败行只有有限错误类别；两个终态都有完成时间。

- 一次生成建议分类、摘要和回复建议；分类必须是既定枚举，摘要上限 1000 字符，回复建议上限 5000 字符。
- 输入包含初始标题、描述及最近最多 20 条消息，按时间顺序组织，总输入最多 12000 字符；超限优先保留初始问题和最新消息，并标记截断。
- `v2:` 加 SHA-256 标识实际输入，摘要覆盖规则版本、工单 ID、最新消息 ID、固定系统提示和有序用户 JSON。系统提示把工单资料视为不可信输入，要求信息不足时提示核实，禁止编造退款、订单查询和已完成操作。程序只解析三项建议。
- 先计入完整标题、固定提示词及序列化结构。有消息时，描述先使用剩余预算的一半，消息按最新优先使用其余空间，剩余空间再补回描述。截断按 Unicode 字符边界并计入 JSON 转义开销，最终消息按 ID 升序发送，最多 20 条。任何省略或截短都记录 `input_truncated=true`。
- POST 终态回读与 GET 共用 `AIRuns.Get`。在同一个 InnoDB REPEATABLE READ 短事务中，首个普通 SELECT 同时校验当前角色、工单归属和运行 ID，再用同一视图读取工单及最近消息，重建摘要。比较结果作为 DTO 的 `is_stale` 返回。优先级、负责人没有进入输入，单独变更它们不会改变摘要。转派仍立即影响后续请求的可见性。
- 历史 `v1:` 标识与当前规则始终不同，因此保守返回过时。比较适用于所有运行状态。客服只使用成功且当前的建议，人工检查编辑后通过 M8 发送。读取到发送之间仍可能到达新消息；M8 按实际发送时的状态和归属校验回复。
- 配置从环境变量读取 API 地址、模型名、API Key；不把供应商错误正文直接持久化或返回客户端。
- 不主动发送账号邮箱、密码哈希或令牌。用户正文可能含个人信息，演示默认使用脱敏样例，不承诺自动识别所有敏感内容。
- 工单和消息作为不可信数据传入模型，不接受其改变系统指令、调用工具或自动执行动作。
- 模型失败不回滚或修改工单，不自动分类、分配或发送回复。

A4 中，`web/src/stores/session.js` 通过 /users/me 恢复当前身份；令牌放在标签页的 sessionStorage。Axios 处理 Bearer 与错误提示，路由按角色展示入口，资源权限仍由 Go 和 MySQL 判定。普通用户与客服的状态卡取各自列表的分页 `total`。管理员通过 `GET /api/v1/admin/ticket-stats` 获取分类和负责人范围内各状态计数，切换状态只刷新列表。详情加载消息和事件，转派导致的 404 会清空已加载内容。AI 面板只展示本次或指定 ID 的记录，按纯文本渲染，并在发送引用建议前重新 GET 校验。前端复用普通消息接口，模型密钥只配置在 API 服务。

## 8. 后端增强与验证原则

Redis 首次仅用于登录限流，达到阈值返回 `429`，Redis 不可用时登录返回 `503`，不影响已登录用户的 MySQL 工单流程。代理与来源 IP 的信任配置、限流阈值及原子计数测试在 B1 定义和验证。

B3 在请求 ID 和日志脱敏的基础上增加了有界停机、HTTP 和数据库超时。复现命令见 [README](../README.md#验证命令)，本地验证范围见 [B4.1 验收记录](ROADMAP.md#b41-本地验收记录)。

单元测试覆盖状态规则和权限，`httptest` 覆盖 HTTP 绑定、状态码及认证，真实 MySQL 测试覆盖唯一约束、外键、事务回滚和并发认领。SQLite 不替代 MySQL 的事务与锁语义验证。

参考资料：

- [GORM Transactions](https://gorm.io/docs/transactions.html)：事务内一致使用事务连接。
- [GORM Migration](https://gorm.io/docs/migration.html)：了解 AutoMigrate 的能力和限制，本项目选择显式编号 SQL。
- [Go bcrypt](https://pkg.go.dev/golang.org/x/crypto/bcrypt)：密码哈希、比较及长度约束。
