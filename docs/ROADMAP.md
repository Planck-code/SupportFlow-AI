# SupportFlow AI 开发路线与验收

> 第一阶段 MVP 和第二阶段 A1～A4 已验收。A3 已通过本地模拟和 DeepSeek 真实调用验证。
> 更新日期为 2026-12-26。
> 产品约束见 [PRD.md](PRD.md)，目录、表与 API 见 [ARCHITECTURE.md](ARCHITECTURE.md)。

**[B4.1 已验收](#b41-本地验收记录)，[B4.2 Go CI 已验收](#b42-go-ci-验收记录)，[B4.3 迁移回归已验收](#b43-迁移回归验收记录)，[B4.4 数据库回归已验收](#b44-数据库与限流回归验收记录)，[B4.5 浏览器回归已验收](#b45-前端构建与浏览器验收记录)。** B1 修正版已通过隔离复验，B2、B3 已有专项验收记录。当前迁移基线为 `000006`。先让其他开发者能在干净环境复现结果，再逐步解决重复写入、权限变化、模型故障与发布恢复问题。

## 1. 执行方式与全局约束

每次选一个带复选框的任务。按文档顺序推进，若调整次序，先满足该项列出的前置条件。每项都能在前置版本上单独验证，无需等待后续功能。下列新接口、状态码、默认值和工具均为拟议方案，实际可用能力以已验收记录为准。

- 使用单体架构，不自行创建 Git 分支，不修改项目外文件。
- 按任务创建文件，不一次性生成后续模块、空目录或前端工程。
- 增加依赖前说明用途，核验兼容性并锁定版本。
- Handler 负责 HTTP，Service 负责规则与事务，Repository 负责数据访问。
- 重要业务逻辑有测试；数据库语义通过真实 MySQL 验证。
- 每项交付用中文说明文件变化、执行流程、学习点、运行方法、真实测试结果和未验证部分。
- README 随可运行能力同步更新，不把未来计划描述成现有功能。
- 每个任务实际验收通过后独立提交并推送当前分支；提交信息使用 Conventional Commits 前缀及中文描述。缺少真实验收时保留工作区，不强制推送或覆盖远程历史。
- 每个任务优先补充可失败的验收测试，再实现最小行为，运行针对性检查及全量检查。

无需在开始前学完全部技术。文档中的后续任务是路线，不构成一次性实现全部阶段的指令。

### 如何判定一项完成

- 开始前写下一个可复现的失败场景或基线。交付时记录任务编号、日期、环境、迁移版本、执行命令、预期与实际结果、证据位置及未验证项。必需场景未执行或失败时保留 `[ ]`，通过后改为 `[x]`。
- Go 变更执行第 6.2 节的基础检查。涉及并发时加竞态检测和真实数据库竞争用例。前端变更执行生产构建和相关浏览器用例。文档任务核对命令、链接和可复现步骤。
- 每次变更表结构都新增编号迁移，保留已应用的 SQL。同步更新版本断言、测试库清理顺序和部署检查。在独立空库验证全量升级，在含历史样本的上一版本验证升级后数据不丢失。破坏性回退只在临时库演练。
- 自动验收使用合成工单、随机凭据和本地模拟供应商。真实模型调用单独说明范围与费用，结果单独记录。日志、测试报告和 CI 产物不得包含密钥、令牌或客户正文。

## B4 自动化交付与求职演示

复用 [隔离验收脚本](../scripts/test-b1.ps1) 和 [集成测试](../tests/integration)，让测试失败能阻止错误版本通过检查。保留 Windows 本地入口，GitHub Actions 分别执行 B4.2 的 Go 检查、B4.4 的数据库集成回归和 B4.5 的前端构建与浏览器验收。

- [x] **B4.1 统一验收入口和项目状态**（前置 B1～B3）
  - 技术方案：整理 README 的快速启动、三角色演示和验证命令，核对 PRD、架构说明与本表。列清 Go、Node、Docker、PowerShell、浏览器各自用于哪些任务。
  - 验收标准：从干净检出按说明启动独立环境，完成注册、认领、回复、解决、关闭和模拟 AI 故障后人工回复。记录实际命令并验证清理后可重跑。
  - [验收记录](#b41-本地验收记录) 包含实际命令、数据库核对结果与验证边界。
- [x] **B4.2 自动检查 Go 代码和构建产物**（前置 B4.1）
  - 技术方案：按 `go.mod` 选择 Go 版本，依次检查格式、vet、普通测试、竞态和 api、admin、migrate 构建。格式检查发现文件名时显式失败。
  - 验收标准：真实 CI 运行留下各步结果和覆盖率报告。在临时副本验证格式错误或失败测试会使作业失败，修复后通过。报告区分普通测试和独立 API 进程覆盖范围。
  - [验收记录](#b42-go-ci-验收记录) 包含远端作业、覆盖率报告和临时副本失败验证。

- [x] **B4.3 让迁移测试支持后续新增表**（前置 B4.2）
  - 技术方案：核对 [迁移测试](../tests/integration/database_test.go) 与 B1 脚本中写死的版本 6，统一最新版本校验，按外键逆序清理自建表。[B2 基准](../tests/integration/b2_bench_test.go) 单独固定 v5 → v6 的历史对照。
  - 验收标准：空库升级、重复升级、带数据的 v5 → v6、测试库逐步回退及再次升级均通过。用临时测试迁移验证新增一版后最新版本检查仍生效，历史基准仍只比较 v5、v6。
  - [验收记录](#b43-迁移回归验收记录) 覆盖正式 v6、临时 v7、失败清理和三档历史基准。

- [x] **B4.4 在 CI 运行真实 MySQL 和 Redis 回归**（前置 B4.3）
  - 技术方案：每个作业提供独立 MySQL 库和 Redis 命名空间。等待服务就绪后串行使用同一测试库，运行第 6.2 节的带标签测试。失败也回收本次创建的资源。
  - 验收标准：CI 报告出现迁移、并发认领、回复回滚、AI 转派、Unicode 登录限流和 Redis 窗口用例。缺失依赖时作业明确失败。连续两轮通过且无残留测试表。
  - [验收记录](#b44-数据库与限流回归验收记录) 包含作业日志、六项用例、清理和依赖故障验证。

- [x] **B4.5 自动运行前端构建和浏览器验收**（前置 B4.4）
  - 技术方案：在 `web` 运行 `npm ci`、`npm run build`，为运行器准备浏览器并处理 `npm.cmd` 的平台差异。用本地模型运行三角色和登录用例，另设 `B2_BROWSER=1` 运行统计卡片用例。
  - 验收标准：CI 分别显示三角色、登录 429 与 Redis 停机 503、统计卡片筛选和旧响应覆盖保护的结果。缺少浏览器时明确失败，真实模型请求数为 0。
  - [验收记录](#b45-前端构建与浏览器验收记录) 包含五项浏览器结果、模型计数与失败验证。

## 2. 第一阶段：可独立运行的 MVP

执行顺序为 M1 → M2 → M3 → M4 → M5 → M6 → M7 → M8 → M9 → M10。

### M1 服务骨架

- [x] 建立 Go Module、Gin 服务入口、环境配置、基础请求 ID 与结构化日志。
- [x] 提供 `GET /healthz`，建立基础 README 和配置样例。
- [x] 测试健康响应和配置校验；日志不记录认证信息或请求正文。

**验收：**服务可以启动，健康接口返回 `200`；非法端口等配置错误明确报错。只校验本任务实际使用的配置，不提前要求 JWT、Redis 或模型密钥。此时不提供数据库就绪检查。

**学习点：**Go Module、包的职责、Gin 路由、HTTP 服务生命周期、`slog`。

### M2 数据库基础

- [x] 增加 Compose MySQL、环境变量、连接池与连接超时。
- [x] 建立编号 SQL 迁移和显式运行方法，使用迁移工具验证空库连接与版本管理；业务表在所属任务逐步添加。
- [x] 增加 `GET /readyz`，同步 README 的数据库启动、迁移和检查步骤。

**验收：**干净数据库可执行迁移流程；数据库正常时 readiness 返回 `200`，连接失败时返回 `503`；存活接口不因数据库失败变为失败。不硬编码密码，不把容器启动等同于数据库就绪。

**学习点：**DSN、连接池、Compose、连接与查询超时、存活和就绪区别。

**本轮状态：**真实 Docker MySQL、GORM 连接、迁移及数据库停机/恢复验收已通过，详见 6.5。按一个 ROADMAP 任务一次提交的规则交付 M2，停止在本阶段，不进入 M3。

### M3 普通用户注册

- [x] 新增 `users` 迁移、用户 Repository、注册 Service 和 DTO。
- [x] 实现 `POST /api/v1/auth/register`，邮箱规范化、唯一约束、bcrypt 哈希。
- [x] 测试重复邮箱、并发重复注册、空输入、非法邮箱及密码字节边界。

**验收：**有效注册返回 `201`；重复邮箱返回 `409`；不能注册客服或管理员；数据库和响应中没有明文密码，响应不含密码哈希。

**学习点：**DTO、唯一索引、ORM 错误映射、bcrypt、字节与字符区别。

**本轮状态：**000002 users 迁移、注册分层与真实 MySQL 验收已完成。Handler 拒绝任何 role 字段，Service 固定 user，密码不 trim，字节范围 8～72；数据库保证邮箱唯一。开发库仅向上升级至 2、dirty=false，没有测试用户。详细结果见 6.6，不进入 M4。

### M4 登录与认证

- [x] 实现登录、JWT 生成与验证、中间件、`GET /api/v1/users/me`。
- [x] 请求查库加载当前用户和角色，不使用客户端传来的角色决定权限。
- [x] 测试正确登录、错误凭据、无令牌、过期、伪造签名、错误算法及无效用户。

**验收：**正确登录可访问当前用户；错误凭据或令牌返回 `401`；JWT 密钥缺失时启动失败。说明客户端退出不等于撤销已签发令牌。

**学习点：**JWT、Gin 中间件、认证和授权、`context.Context`。

**本轮状态：**登录、JWT 与当前用户查询已通过普通测试、真实 MySQL 与 API 网络验收；详情见 6.7。数据库迁移仍为 2，不进入 M5。

### M5 工作人员初始化

- [x] 增加创建管理员和客服的命令，通过 STAFF_PASSWORD 读取密码。
- [x] 增加 `GET /api/v1/admin/agents` 分页接口。
- [x] 测试角色限制、重复账号和管理员查询权限。

2026-11-22 验收通过。真实 MySQL 测试运行 CLI，检查密码哈希、角色和重复创建保护。列表验证默认/指定分页、客服总数、稳定顺序、越界空页及鉴权，管理员降权后旧令牌返回 403。演示库的真实 HTTP 请求得到管理员 200、客服 403、匿名 401。gofmt、普通测试、vet、API/CLI 构建及完整 integration 测试均通过。

**验收：**能初始化两名客服和一名管理员用于演示；重复创建不会覆盖账号；普通用户和客服不能调用管理员列表；公开注册不能提权。

**学习点：**命令行入口复用业务能力、最小权限、敏感参数处理。

### M6 工单提交与查询

- [x] 新增 `tickets/ticket_events` 迁移、模型、查询、创建事务与创建事件。
- [x] 实现创建、列表、详情、队列和事件读取接口。
- [x] 按角色限制查询，提供独立的队列摘要 DTO，测试分页与筛选。

2026-11-22 验收通过。开发库从 2 向上迁移到 3，dirty=false。专用空 MySQL 库验证 000003 up/down、重复 up、完整 down/up，启动 cmd/api 通过 HTTP 验证创建、跨用户隔离、客服摘要、管理员筛选及事件读取。测试数据中相同创建时间的工单按 ID 稳定分页。测试库拒绝事件 INSERT 后返回安全 500，工单数和事件数均保持原值。gofmt、普通测试、vet、api/migrate/admin 构建和完整 MySQL 集成测试通过。

**验收：**创建工单和事件一起成功或回滚；用户只能读取自己的记录；客服只能读取自己负责的详情；管理员可读取全部。未分配队列没有正文或用户资料，客服不能通过详情或事件接口绕过限制。

**学习点：**一对多、外键、分页、复合索引、数据权限、事务。

### M5.1 管理员创建工作人员（M6 后独立补充）

- [x] CLI 初始化首个管理员；管理员 API 只接受四个约定字段，复用 CreateStaff 创建 admin 或 agent。
- [x] 通过数据库当前角色授权，以成功响应的 request_id 关联操作者、新账号和角色的 slog 审计记录。
- [x] 在专用空库启动实际 API，验证两类新账号登录、客服列表、401/403/400/409/500、降权、重复创建保护和日志脱敏。

2026-11-22 实测通过。普通测试、vet、三个入口构建、全部真实 MySQL 测试及 M6 五个路由回归均通过。开发库仅读取迁移版本，结果为 3、dirty=false。

### M7 认领、分配与转派

- [x] 实现 `claim` 和 `assignee` 接口，统一事务内工单行锁与事件写入。
- [x] 测试管理员分配目标、角色权限、非法状态、同值分配和并发认领。
- [x] 在真实 MySQL 中验证事件写入失败会回滚负责人及状态变化。

2026-11-23 在专用空库启动实际 API，经 HTTP 验证两个客服并发认领分别返回 200 和 409，仅写入一条认领事件。管理员分配与客服认领并发时，测试核对最终负责人及与执行顺序一致的事件。转派后原客服读取详情和事件均返回 404，新客服均返回 200。同负责人分配保留更新时间和事件数。测试库的约束分别令认领、分配和转派的事件插入失败，三种操作均返回安全的 500，工单及事件历史均保留操作前的值。开发库迁移版本为 3，dirty=false。

**验收：**两名客服同时认领仅一人成功；另一人收到 `409`。非管理员不能转派；只能转派处理中工单；转派后原客服的详情和事件读取被拒绝。

**学习点：**`SELECT ... FOR UPDATE`、事务连接传递、并发竞争、原子业务更新。

本轮 `gofmt -l cmd internal tests` 输出为空，`go test -count=1 ./...`、`go vet ./...` 及 api、admin、migrate 三个入口构建均通过。`go test -tags=integration -count=1 -v ./tests/integration` 全部通过，覆盖 M2～M6、M5.1 和 M7 的真实 MySQL 场景。

### M8 工单沟通

- [x] 新增 `ticket_messages` 迁移，实现消息分页和回复接口。
- [x] 回复在工单锁内判权、校验状态，消息和回复事件一起提交。
- [x] 测试普通用户、当前客服、其他客服和管理员回复权限，以及转派与回复并发。

**验收：**只允许所属用户和当前负责客服在可回复状态写入；管理员只能读取；转派与回复按事务顺序判权；消息写入与事件写入一起回滚。

**学习点：**不可变消息、子资源授权、Unicode 长度、事务串行化。

2026-11-23 使用实际 API 和 MySQL 8.4.13 验证了创建、认领、双方回复、分页、转派和新客服回复。回复先持锁时，回复 201、转派 200，数据库中回复事件先于转派事件。转派先持锁时，转派 200、原客服回复 404，工单只新增转派事件。分别拒绝消息和事件 INSERT，两个请求均返回安全的 500，均未留下消息或新增事件。专用空库验证了 1→2→3→4、逐步 down、完整 down 和重新 up。普通测试、vet、三个入口构建及全部 MySQL 集成测试通过。

开发库仅执行 `cmd/migrate up`，版本查询从 3、`dirty=false` 变为 4、`dirty=false`。网络验收、故障注入和回滚测试均在独立空测试库中执行。

### M9 处理闭环

- [x] 实现优先级、解决、重开、关闭接口及对应事件。
- [x] 用表驱动测试覆盖 PRD 中的状态和角色组合。
- [x] 集成验证回复与解决、关闭的并发，以及状态更新和事件回滚。

**验收：**只有当前客服可解决，只有所属用户可重开，所属用户或管理员可关闭已解决工单；关闭是终态。重复状态动作返回 `409`；同值优先级更新不重复写事件。

**学习点：**显式状态机、业务错误、表驱动测试、事务边界。

2026-11-23，实际启动 `cmd/api` 并连接独立空 MySQL 8.4.13 测试库，通过网络完成创建、认领、双方回复、调整优先级、解决、重开、再次回复、再次解决和用户关闭，另验证管理员关闭。每次状态转换保留负责人，同值优先级保留更新时间及事件总数。

并发验收通过九组实际 HTTP 请求。回复先于解决时二者均成功，解决先于回复时后者为 409。先经 API 解决工单，再验证关闭与回复的两种顺序，最终均只新增关闭事件。转派先于解决时原客服得到 404，解决先于转派时管理员得到 409。两次解决、两次重开、两次关闭分别各有一次成功，均只写一条事件。测试库分别拒绝 tickets UPDATE 和事件 INSERT 后，状态与优先级写入均返回安全的 500，数据库里的工单详情（含更新时间）与事件列表均与请求前相同。

普通测试、vet、三个命令入口构建及全部 MySQL 集成测试通过。开发库只查询迁移版本，结果为 4、`dirty=false`。

### M10 可复现交付

- [x] 增加 API Dockerfile 与 Compose 服务，保留显式迁移步骤。
- [x] 整理 PowerShell 可执行的请求示例、示例账号创建步骤及端到端流程。
- [x] README 覆盖环境准备、启动、迁移、初始化人员、测试及常见失败排查。

2026-11-24 在 Docker Desktop Linux 引擎上使用独立项目名、env 文件、回环端口和新命名卷验收。MySQL 8.4.13 healthy 后确认库内无表，再构建两种镜像。实际构建器为 Go 1.27.4 linux/amd64。API 和 tools 镜像大小分别为 44,962,699 和 36,474,609 字节（本机 `docker image inspect .Size`）。API 以 UID 65532 运行。工具容器执行两次 up，版本均为 4、dirty=false，admin CLI 成功初始化首个管理员。

Windows PowerShell 5.1 及 PowerShell 7 分别连续执行两次网络演示，每轮完成一张关闭工单和一张转派工单，核对 3 条消息、10 条闭环事件和原客服的三个 404。重启 API 和 MySQL 后重新登录，仍可查询先前关闭的工单、消息和事件。保持 API 进程运行并停止独立 MySQL，实测 healthz=200、readyz=503；恢复数据库后两者返回 200。

宿主机 `go run ./cmd/api` 通过独立实例的宿主机映射端口读库，两个探针均返回 200。格式检查、普通测试、vet、api/admin/migrate 三个构建、Compose 配置检查及全部真实 MySQL 集成测试均通过。集成测试使用独立实例中新建并核验的空测试库，覆盖权限、事务回滚及并发操作。

**验收：**从空数据库按文档完成注册、创建、认领、回复、解决、重开、再次解决、关闭，并另外演示管理员分配与转派。运行必要的权限和并发测试，不依赖前端。

**阶段门槛：**M1～M10 验收成立；基础检查和 MySQL 集成测试真实执行；未验证内容单列说明。

## 3. 第二阶段：AI 辅助与演示

仅在 MVP 验收后进入，顺序为 A1 → A2 → A3 → A4。

| 任务 | 交付内容 | 独立验收 |
| --- | --- | --- |
| A1 模型调用边界（已验收） | Chat Completions HTTP 客户端、可选环境配置、20 秒超时、可注入假客户端 | 本地协议测试通过，覆盖成功、超时、取消、上游错误和非法输出 |
| A2 分析记录与接口（已验收） | `ai_runs` 迁移、触发与查询、结构校验、快照标识 | 分类在枚举内；摘要与建议长度合规；超时和异常记录失败；只允许当前负责客服触发；查询不绕过工单归属 |
| A3 人工使用闭环（模拟与真实模型均已验收） | 输入截断、结果时间与过时标记、可复制编辑建议的 API 使用示例 | 最近消息变化后旧结果标记过时；人工确认后通过普通消息接口回复；AI 故障不影响工单；真实模型至少调用一次 |
| A4 最小 Vue 演示端 | Vue 3 + Element Plus，登录、用户工单、客服队列与详情、管理员分配、AI 结果展示 | 三角色可演示主流程；可复制编辑 AI 建议；模型失败仍可回复；浏览器不得获取模型密钥 |

A1～A4 已验收。A3 先通过请求示例演示，A4 再提供页面交互，后端验收可独立于前端运行。

**阶段门槛：**模型调用不持有数据库事务；AI 不自动回复或改分类；一次真实验证与自动化假客户端测试分别报告。人工确认后发送的内容与普通客服回复采用相同权限校验。

**学习点：**HTTP 客户端、外部 API 超时、结构化输出、不可信输入、测试替身、失败隔离。

### A1 验收记录

2026-11-26，使用 `httptest.NewServer` 检查实际 POST 的路径、消息、模型名与 Bearer 头。分别验证了调用总超时、调用方更早的截止时间、请求进行中的取消、网络故障、401/429/500、缺失字段、空输出和超过 1 MiB 的响应。非成功请求只发送一次；302/307/308 的目标均未收到请求。测试还验证了不受信任的 TLS 证书会被拒绝，以及错误和日志中没有测试密钥、提示词或上游错误正文。模型通信验收使用本地模拟供应商。真实模型调用安排在 A3。

格式、普通测试、vet、api/admin/migrate 三个构建和 Compose 配置检查均通过。在独立项目中实际构建 API 和工具镜像，以独立空库执行迁移，未提供模型凭据时容器启动正常，healthz 和 readyz 均为 200，M10 演示完成工单闭环与管理员转派。API 镜像内的 Go TLS 探针使用系统证书验证了公共站点的证书链及主机名，仅执行 TLS 握手。另建的专用空 MySQL 测试库通过完整集成回归，用时 25.683 秒。开发库迁移版本为 4、dirty=false。

### A2 验收记录

2026-11-26，迁移 000005 新增 `ai_runs`。独立空 MySQL 8.4.13 测试库验证逐版本升级、5 → 4、完整回滚和再次升级；开发库从 4 仅向上迁移至 5，`dirty=false`。

- 真实 `cmd/api` 通过 HTTP 调用本地模拟供应商，负责客服 POST 得到 201，客服及管理员 GET 得到 200。测试覆盖错误角色、跨工单 ID、历史读取、非法输出、上游错误、超时和调用方断开；失败结果和安全类别已核对数据库记录。
- 将 API 连接池限制为一条连接并暂停供应商响应，用户回复和管理员转派均能完成。原客服的 POST 最终返回 404，新客服读到已保存结果。另一次暂停期间解决工单，原本合法发起的记录仍能完成。强制 MySQL 拒绝终态更新时，API 返回 500，该条记录保持 running。
- 普通测试、vet、格式检查、三个入口构建、真实 MySQL 集成回归及 Compose 配置检查通过。独立 Compose 项目构建 API 和工具镜像，在独立卷迁移至 5，两个健康探针返回 200。关闭 AI 配置时 M10 演示完成；启用本地固定响应模拟器后，容器 API 的分析 POST 返回 201，GET 返回 200。
- A2 全程使用假客户端和本地 HTTP 供应商。真实模型、过时标记及人工使用流程留到 A3。

### A3 模拟验收记录

- `v2:` 快照在 12000 字符内兼顾完整标题、原始问题和最新沟通。表驱动测试覆盖 emoji、JSON 转义、边界值和剩余预算回收。历史 v1 结果可读并标为过时。
- 独立空 MySQL 8.4.13 和真实 API 验证了 POST 回读期间新增消息、旧结果与新分析并存、转派权限、无关字段变更及关闭 AI 配置后的历史查询。普通测试、格式检查、vet、三个入口构建、完整带标签的集成回归、Compose 配置、镜像构建及隔离容器启动均通过。开发库版本 5，`dirty=false`。
- Windows PowerShell 5.1 与 PowerShell 7 分别跑通 A3 模拟编辑脚本及原 MVP 脚本。容器演示库的 `local-demo` 共留下 4 条成功与 2 条预期失败记录；两次故障后均能继续普通回复、解决、关闭。自动演示使用 `-SimulateReview`。
- 此轮模拟验收未调用真实供应商。

### A3 DeepSeek 真实验收记录

2026-12-26，A3 独立验收在合成工单上完成一次真实分析，返回 201。此记录对应当时的本地验证环境。B4.1 仅使用本地模拟供应商。

### A4 可视化演示验收

2026-12-01，Vue 三角色工作台已通过真实浏览器、Go API、隔离 MySQL 和本地模拟供应商联调。实际执行 npm ci、生产构建、Compose 配置检查、镜像构建及容器启动。Edge 自动化覆盖注册登录、队列认领、双向消息、过时建议复查、编辑发送、模拟故障后的普通回复、优先级和状态闭环、创建工作人员、分配转派、旧客服 404、管理员按运行 ID 查询、刷新、退出及无效令牌。页面截图保存在 docs/screenshots。迁移版本为 5。此轮浏览器验收未调用真实模型。

## 4. 第三阶段：后端工程增强

按 B1 → B2 → B3 → B4 推进，不顺带引入缓存、消息队列或后台任务框架。

| 任务 | 交付内容 | 独立验收 |
| --- | --- | --- |
| B1 Redis 登录限流 | 来源和账号维度限流、原子计数、过期策略、可信代理配置 | 触发阈值返回 `429`；Redis 故障时登录返回 `503`；已登录工单业务继续可用；验证并发计数和过期恢复 |
| B2 查询与基础统计 | `GET /api/v1/admin/ticket-stats` 按状态计数；样本数据、EXPLAIN、基准记录 | 统计与样本一致；有可复现实测结果；解释索引对具体查询的作用及限制 |
| B3 运行可靠性 | 优雅停机、HTTP 与查询超时检查、请求日志和敏感信息审查 | 停机时有界等待在途请求并释放资源；超时可验证；日志不包含密码、令牌和工单正文 |
| B4 CI 与求职展示 | 自动化检查、空库及升级迁移检查、架构讲解、演示脚本 | CI 真实通过；干净环境可运行；能解释授权、事务、索引和 AI 失败处理 |

### B1 Redis 登录限流复验

2026-12-02 复现旧 ACL 文件导致 Redis 再次启动失败。当时修正后通过了普通测试、vet、API 构建、Compose 配置检查和集成测试编译，Docker Desktop 不可用，完整回归待复验。

修正版统一由 redis 用户在专用目录生成并替换 ACL，验收脚本检查停启前后 Redis 容器 ID 和 API 启动时间。账号维度使用 MySQL 邮箱排序权重生成摘要，真实 HTTP 用例覆盖 Unicode 等价邮箱与账号注册前后的共享额度。复验入口为 `scripts/test-b1.ps1`。

2026-12-26 项目审查时，修正版通过上述隔离脚本。默认 IP 和账号额度为每 60 秒 30 次和 5 次。Redis 停机期间登录返回 503，已有会话仍可创建和读取工单。原 Redis 容器重启后登录恢复，API 未重启。三角色浏览器流程、登录限流与 Unicode 等价邮箱用例通过。集成测试包耗时 79.302 秒，限流包耗时 1.449 秒。本轮使用本地模拟模型。

### B2 与 B3 验收记录

B2 已实现管理员聚合、页面适配和迁移 000006。独立 MySQL 8.0.26 上完成三档样本的索引前后对照、迁移回滚和真实 HTTP 验证。测量条件见 [B2 性能分析](B2-PERFORMANCE.md)。B3 已实现有界停机、请求与事务截止时间、代理及客户端预算和日志脱敏，复现步骤见 [README](../README.md#b3-服务运行可靠性)。后续工作见 [B4 任务清单](#b4-自动化交付与求职演示)。

B3 隔离验收记录（2026-12-02）：Linux API 容器收到 `docker stop` 的 SIGTERM 后，已等待超过 11 秒的本地模拟调用成功返回 201。另一轮耗尽宽限期后，独立 MySQL 中的运行记录为 `failed/canceled`。两轮容器均以 0 退出。Windows 独立控制台发送 CTRL_C_EVENT 后退出码为 0，占用监听端口时退出码为 1。独立 MySQL 事件索引锁等待触发 504，工单状态与事件历史保持一致。Redis 故障隔离、Edge 三角色流程和统计卡片浏览器用例均随本轮回归通过。开发库只读核验为版本 5、dirty=false，测试库迁移至 6。真实供应商调用 0 次。

Redis 不用于工单缓存。若没有实际查询瓶颈，缓存继续推迟。

### B4.1 本地验收记录

**2026-12-26，Windows，PowerShell 7.6.9，Docker 29.9.2 / Compose 5.6.1，MySQL 8.4.13，Redis 7.4，Go 1.27.0，Node.js 24.19.0，npm 11.17.0，Edge。** 原 README 把 B1 标为待复验，PRD 只记录到 M6，启动、角色演示与故障验证分散。现在统一从 [README 快速启动](../README.md#从空环境启动-docker-演示) 进入。

**操作与隔离**　基线为 `f3a35ef`。在项目内用 `git worktree add --detach .cache/b41-demo-34ed6a80 HEAD` 创建干净检出，另用 `git -c core.autocrlf=false worktree add --detach .cache/b41-demo-7f9ab535 HEAD` 复核 LF 检出。每个检出都从新版 README 直接取第 1～5 步 PowerShell 代码块，完整执行两轮。每轮开始前确认 `git status --porcelain` 为空，目录中没有 `.env`、`.env.demo`、`.cache` 或 `web/node_modules`。未使用主工作区的未提交代码或开发库。

下列为第 1 步生成随机配置并按第 2～3 步定义 `DemoCompose` 和初始化管理员时执行的主要命令。完整参数、凭据生成与异常处理以 README 为准。

```powershell
DemoCompose config --quiet
DemoCompose build api tools mock-ai web
DemoCompose up -d --wait mysql redis
DemoCompose run --rm tools up
DemoCompose run --rm tools version
DemoCompose run --rm -e STAFF_PASSWORD --entrypoint /app/admin tools -role admin -email $admin.UserName -display-name 'Demo Admin'
DemoCompose up -d --wait api mock-ai web
$url = 'http://127.0.0.1:18080/api/v1'
./scripts/demo-mvp.ps1 -BaseUrl $url -AdminCredential $admin
./scripts/demo-ai.ps1 -BaseUrl $url -AdminCredential $admin -LocalMock -SimulateReview
```

| 检查项 | 预期 | 各轮实测 |
| --- | --- | --- |
| 空库启动 | 迁移成功，API 与网页可访问 | `schema_migrations` 为 `6 / dirty=false`。`/healthz`、`/readyz`、Web 首页均为 200 |
| [三角色脚本](../scripts/demo-mvp.ps1) | 注册、创建客服、认领、双向回复、解决、重开、再解决、关闭，转派后撤销原客服访问 | 工单 1 为 `closed`，3 条消息、10 条事件。工单 2 转派成功，原客服读详情、消息、事件均为 404 |
| [模型故障脚本](../scripts/demo-ai.ps1) | 旧建议过时可重新分析，模拟上游故障后仍可普通回复和关单 | 分析 ID 1、2 成功。工单 4 分析返回 502，客服发普通消息返回 201，用户关闭成功。库中 `ai_runs` 成功 2 条、失败 1 条 |
| 数据复核 | 故障不会自动发消息或阻塞状态变化 | 只读查询 `tickets`、`ticket_messages` 和 `ticket_events`，故障工单恰有 1 条消息，事件依次为 `created → claimed → message_added → resolved → closed` |
| 清理并重跑 | 旧项目无残留，新项目从空库开始 | 执行 `DemoCompose down --volumes --rmi local`、`Remove-Item -LiteralPath .env.demo` 并清除凭据变量。按项目标签查容器、卷和网络，按名称查镜像，均为空。项目名随机部分前八位分别为 `50cd8138 → 3afc2831` 和 `d2e94f14 → d5c1ed66`，每次重跑工单编号从 1 开始 |

**补充验证**　按 [README 验证命令](../README.md#验证命令) 在另一干净检出中执行 `npm.cmd ci`、`npm.cmd run build`（`web` 目录）和 `pwsh -NoProfile -File ./scripts/test-b1.ps1`（根目录）。构建成功。Edge 登录故障用例 1/1、恢复后登录限流和三角色用例 2/2 通过。脚本执行 `go test -tags=integration -count=1 ./tests/integration ./internal/ratelimit`，两包分别用时 73.220 秒和 1.336 秒。`go test -count=1 ./...` 与 `go vet ./...` 通过。`gofmt -l cmd internal tests scripts` 在 Windows 默认 CRLF 检出列出 97 个文件，同一提交按 LF 检出后输出为空。

**验证边界**　以上表格记录脚本断言和数据库核对结果。浏览器和脚本自动操作客服的普通回复流程，`-SimulateReview` 模拟编辑与确认，不代表真人审核。真实供应商调用 0 次。未重跑竞态、B2 基准或卡片专项、B3 停机专项，未执行 CI。

### B4.2 Go CI 验收记录

**2026-12-26**　基线 `a5e26f5` 没有工作流，单独运行 `gofmt -l` 在发现未格式化文件时仍退出 0。新增 [Go CI](../.github/workflows/go.yml)，从 `go.mod` 读取 Go 1.27.0。数据库迁移基线仍为 `000006`，本任务没有启动数据库或执行迁移。

**临时副本**　在 Windows、PowerShell 7.6.9、Git Bash 和 GCC 13.1.0 下执行 `git -c core.autocrlf=false worktree add --detach .cache/b42-check-a5e26f5 HEAD`。按顺序取工作流的 `run` 命令，以 `bash --noprofile --norc -e -o pipefail` 执行，首个非零退出码即中止后续步骤。临时文件均未提交。

| 场景 | 预期 | 实测 |
| --- | --- | --- |
| 临时 `cmd/api/b42_probe.go` 含多余空格 | 格式检查列出文件并阻断后续步骤 | `Check gofmt` 指向该文件，退出 1，未执行 vet |
| 移除格式错误，临时 `cmd/api/b42_probe_test.go` 中 `TestB42Probe` 调用 `t.Fatal` | 格式与 vet 通过，普通测试失败 | `Ordinary tests with coverage` 退出 1，未执行报告、竞态或构建 |
| 移除失败测试并从头重跑 | 所有本地步骤通过 | 格式、vet、普通测试、覆盖率报告、竞态和三个构建均通过。三个文件均非空。另按 [README](../README.md#go-ci-与覆盖率) 复核 PowerShell 命令，并单独运行 `go test -count=1 ./...` 通过 |

**远端验证**　提交 `2bfa23a` 推送到 `master` 触发 [GitHub Actions 第 1 次运行](https://github.com/Planck-code/SupportFlow-AI/actions/runs/51939008406)。[Ubuntu 24.04 作业日志](https://github.com/Planck-code/SupportFlow-AI/actions/runs/51939008406/job/160585034901) 中可逐步核查以下命令，全部通过。

```bash
gofmt -l .  # 工作流另检查输出非空时退出 1
go vet ./...
go test -count=1 -coverprofile=coverage.out ./...
go tool cover -func=coverage.out > functions.txt
go test -race -count=1 ./...
go build -trimpath -o bin/api ./cmd/api
go build -trimpath -o bin/admin ./cmd/admin
go build -trimpath -o bin/migrate ./cmd/migrate
```

**报告与边界**　远端普通测试语句覆盖率为 40.5%。摘要和 [go-coverage 报告](https://github.com/Planck-code/SupportFlow-AI/actions/runs/51939008406/artifacts/17908309250) 标明统计范围，报告保留 14 天。`coverage.out` 保存原始数据，`functions.txt` 提供函数明细，`coverage.md` 说明统计口径。未启用 `integration` 标签，未采集独立 API 进程覆盖率。未运行真实数据库、浏览器或模型。失败注入只在临时副本执行，远端运行没有提交故障样本。

### B4.3 迁移回归验收记录

**2026-12-26**　Windows、PowerShell 7.6.9、Go 1.27.0、Docker 29.9.2、MySQL 8.4.13。以 `c3ab85f` 为基线，用 `git -c core.autocrlf=false worktree add --detach` 在项目缓存目录建立两份检出，仅带入本任务的脚本与测试改动。使用随机容器名、回环动态端口、随机凭据与独占空库，未接触开发库。

**失败基线与临时迁移**　在其中一份检出的 `migrations/` 下临时增加 `000007_b43_probe.up.sql` 和对应的 `.down.sql`。前者创建通过 `run_id` 外键引用 `ai_runs(id)` 的 `b43_probe` 表，后者删除该表。改动前运行 `TestDatabaseAndMigrations`，旧测试在 v6 误判已到最新版，重复升级断言失败，固定清理清单残留 `b43_probe`、`ai_runs`、`tickets`、`users` 四张表。该临时容器已销毁。

| 验收项 | 预期与实测结果 |
| --- | --- |
| 正式 v6 | 在同一独占空库连续跑两轮。逐版升级到 v6，重复 `Up` 返回 `ErrNoChange`。逐步回到 v1 后升级至 v6，完整回退到 `ErrNilVersion` 再次升级至 v6。每步版本匹配且 `dirty=false` |
| 带数据升级 | v5 写入用户、工单和消息。v6 出现 `idx_ticket_created`，退回 v5 后索引消失。两次联表核对主键、归属、标题、描述、状态和消息内容均通过 |
| 临时 v7 | 逐版到 v7，重复升级无变化，逐步回到 v1 后两次重建均到 v7。B1 实际读取 v7 且无脏标记。单独复核 B1 判断代码，拒绝 v6、v8、脏 v7 和空结果 |
| 清理边界 | 在非空库中预置 `b43_guard`，测试拒绝运行且原表保留。临时用例在确认 v7 子表存在后主动失败，清理仍成功。通过 `information_schema.tables` 独立核对回收后表数为 0 |
| B2 历史对照 | 在含 v7 的副本中对 1000、10000、100000 行分别运行基准。每档只报告干净的 v5 和 v6，查询结果一致，各档结束均为零残表 |
| 本地 B1 隔离脚本 | 正式 v6、临时 v7 均通过 Redis 停启、浏览器登录故障 1/1、登录限流和三角色 2/2。集成测试包与限流包分别耗时 v6 为 68.474 秒和 1.660 秒，v7 为 81.285 秒和 1.306 秒 |

**复核命令**　单项测试与基准在配置好独立 `DB_*`、`TEST_DATABASE_NAME` 后执行。正式 v6 的专项测试使用 `-count=2`，临时 v7 使用 `-count=1`。B1 在两份检出中分别准备 `web` 依赖后独立运行。

```powershell
go test -tags=integration -count=2 -v -run '^TestDatabaseAndMigrations$' ./tests/integration
foreach ($size in 1000,10000,100000) {
    $env:B2_ROWS = "$size"
    go test -tags='integration,b2bench' -count=1 -v -timeout 12m -run '^TestB2Benchmark$' ./tests/integration
    if ($LASTEXITCODE) { throw 'benchmark failed' }
}
pwsh -NoProfile -File ./scripts/test-b1.ps1
```

格式检查、`go vet ./...`、`go vet -tags='integration,b2bench' ./tests/integration`、`go test -count=1 ./...` 与 `go test -race -count=1 ./...` 均通过。正式迁移保持 `000006`，临时迁移及故障样本不提交。B1 使用本地模拟模型。数据库与 Redis 回归仅在本地执行，未更改 CI。

### B4.4 数据库与限流回归验收记录

**2026-12-26**　基线 `4baf3b5` 的工作流没有运行带 `integration` 标签的测试。提交 `a95eb27` 新增 [独立作业](../.github/workflows/go.yml) 和 [本地共用脚本](../scripts/test-integration.ps1)。[Actions 运行](https://github.com/Planck-code/SupportFlow-AI/actions/runs/51958501710) 与 [回归作业日志](https://github.com/Planck-code/SupportFlow-AI/actions/runs/51958501710/job/160646171945) 记录了 Ubuntu 24.04、Go 1.27.0、MySQL 8.4.13、Redis 7.4 和迁移 `000006` 的验证结果。

**执行方法**　在仓库根目录执行 `pwsh -NoProfile -File ./scripts/test-integration.ps1`。每次生成独立 Compose 项目、随机凭据、动态端口和专用测试库。MySQL 通过账号连接检查、Redis 通过认证 PING 后，在同一库执行两次以下命令。测试包和测试用例串行，测试内部保留真实并发请求。

```bash
go test -tags=integration -count=1 -p 1 -parallel 1 -v ./tests/integration ./internal/ratelimit
```

| 验收场景 | 必须实际通过的测试 | CI 第一轮 | CI 第二轮 |
| --- | --- | --- | --- |
| 迁移、回退和再升级 | `TestDatabaseAndMigrations` | 通过 | 通过 |
| 两名客服并发认领同一工单 | `TestAssignmentLiveMySQL` | 通过 | 通过 |
| 回复或事件写入失败时事务回滚 | `TestMessagesLiveMySQL` | 通过 | 通过 |
| 模型调用期间转派后重新判权 | `TestAIRunsLiveMySQL` | 通过 | 通过 |
| Unicode 等价邮箱共享登录额度 | `TestLoginLimitLive` | 通过 | 通过 |
| Redis 窗口、到期时间和计数上限 | `TestRedisWindow` | 通过 | 通过 |
| 查询实际库名和 `information_schema.tables` | 预期每轮结束为零表 | 0 | 0 |

**远端实测**　`tests/integration` 两轮分别耗时 37.320 秒、35.498 秒，`internal/ratelimit` 两轮均为 0.209 秒。首次运行前也核对了测试库为空。日志末尾记录了两个容器、MySQL 数据卷和项目网络的移除结果。

**失败与回收**　在 Windows、PowerShell 7.6.9 的独立检出中运行相同脚本。分别让 Redis 和 MySQL 容器在启动时退出，两次脚本均返回 1，未进入第一轮。另在临时副本中注入 `TestB44Probe` 主动失败，脚本返回 1，未启动第二轮。正常运行两轮均通过且无残表。四次运行结束后按项目标签查询容器、网络和卷均为空。故障注入仅在本地进行，临时修改未提交。

普通测试、格式检查、vet 及带标签的 vet 通过。集成作业不合并普通测试覆盖率，不运行前端构建或浏览器，模型使用测试替身。未调整正式迁移、业务逻辑或 Go 依赖。

### B4.5 前端构建与浏览器验收记录

**2026-12-26**　基线 `c6e052e` 的 CI 只检查 Go 和数据库，统计筛选与乱序响应共用一个用例。`e9dabd4` 新增 [前端作业](../.github/workflows/go.yml)。[Actions 运行](https://github.com/Planck-code/SupportFlow-AI/actions/runs/51961337659) 和 [作业日志](https://github.com/Planck-code/SupportFlow-AI/actions/runs/51961337659/job/160655093128) 可核对各步骤。环境为 Ubuntu 24.04、Go 1.27.0、Node.js 24.22.3、Chromium 159.0.8154.6、MySQL 8.4.13、Redis 7.4，迁移版本为 `000006`。

**复现**　在 `web` 顺序运行 `npm ci`、`npm run build`。CI 用 `node node_modules/playwright-core/cli.js install --with-deps --no-shell chromium` 准备浏览器，设置 `E2E_BROWSER=chromium`。回到根目录执行 `pwsh -NoProfile -File ./scripts/test-integration.ps1 -Browser`。Windows 默认使用 Edge，参见 [本地步骤](../README.md#前端构建与浏览器回归)。

| 场景 | 验收断言 | 本地 Edge | CI Chromium |
| --- | --- | --- | --- |
| `workspace` | 用户、客服、管理员协作，模型故障后仍可人工回复 | 通过 | 通过 |
| `login429` | 同一账号前五次登录失败返回 401，第六次返回 429，提示秒数等于 `Retry-After` | 通过 | 通过 |
| `login503` | 停止隔离 Redis 后登录返回 503，页面提示服务暂不可用 | 通过 | 通过 |
| `filters` | 切换状态复用统计，分类变化重新聚合，失败显示占位符 | 通过 | 通过 |
| `stale` | 先挂起账单统计，技术分类显示后再放行旧响应，已解决仍为 0，已关闭仍为 1 | 通过 | 通过 |

**模型与数据隔离**　[Go 测试](../tests/integration/browser_test.go) 用随机凭据启动 API，三角色场景的本地模型收到 3 次建议请求和 1 次模拟故障请求，拦截非回环请求的代理计数为 0。统计和 Redis 停机测试禁用模型。脚本设置 `B2_BROWSER=1`，逐项核对浏览器结果。启动后、停止 Redis 前及 503 验证后，测试库残表均为 0。

**本地反例**　Windows、PowerShell 7.6.9 的独立检出中，将 `PLAYWRIGHT_BROWSERS_PATH` 指向空目录并选择 `chromium`，预检报 `Cannot launch browser`，退出码为 1，未创建容器。仅在临时副本移除管理员统计的请求序号判断并重新构建，`filters` 通过，`stale` 失败，脚本返回 1。正式构建五项均通过。按项目标签确认失败和成功后都没有遗留容器、网络或卷。两项故障注入仅在本地执行。

**构建提示**　CI 的 `npm ci` 报告 1 项中等严重度依赖告警，并提示检查 esbuild 安装脚本授权。Vite 提示部分压缩后的分块超过 500 kB。安装和构建均成功，本项未变更依赖或调整分包。

**检查范围**　`gofmt`、`go vet ./...`、带 `integration,browser` 标签的 vet、普通测试和竞态检测通过。浏览器通过 Vite 预览生产构建，访问真实 Go API。本项未修改业务代码、依赖锁文件或迁移，未验证应用镜像交付与容器停机。

## 5. 第一阶段学习顺序

| 顺序 | 知识 | 对应任务与掌握目标 |
| --- | --- | --- |
| 1 | Go Module、包、可见性、结构体与方法 | M1：能说明入口、依赖和职责 |
| 2 | Gin 路由、中间件、JSON 与状态码 | M1、M4：理解一次请求经过哪些步骤 |
| 3 | 环境配置、SQL、连接池、Compose | M2：理解数据库运行与应用连接的区别 |
| 4 | DTO、错误处理、密码哈希 | M3：理解校验、业务错误和安全存储 |
| 5 | JWT、认证、授权、context | M4、M5：区分“是谁”和“能操作什么” |
| 6 | 外键、唯一约束、分页与索引 | M3、M6：理解数据库如何保证基本正确性 |
| 7 | GORM 查询、事务与行锁 | M6～M9：能解释 ORM 背后的 SQL 和并发行为 |
| 8 | 接口、表驱动测试、httptest | 各任务：能测试规则，而不只是手工点接口 |
| 9 | 容器、迁移、可复现交付 | M10：他人可以按 README 重现结果 |

重点理解而非记忆目录：Handler 管协议，Service 管规则，Repository 管查询；认证中间件不能替代资源归属检查；单次 SQL 成功不等于跨表业务原子成功。

## 6. 测试计划与验收纪律

### 6.1 必须覆盖的高风险场景

| 场景 | 所属任务 | 期望 |
| --- | --- | --- |
| 重复邮箱并发注册 | M3 | 只有一个账号创建成功，唯一约束兜底 |
| 伪造角色、令牌过期或签名错误 | M3～M5 | 不提权，无效身份返回 `401` |
| 访问他人工单或其消息、事件 | M6、M8 | 不泄露数据，不可见返回 `404` |
| 两名客服同时认领 | M7 | 一人成功，一人 `409`，事件仅记录成功变化 |
| 转派与回复并发 | M8 | 按锁顺序校验负责人，不用事务外旧状态授权 |
| 回复与解决、关闭并发 | M9 | 状态与消息结果符合串行执行规则 |
| 事件写入失败 | M6～M9 | 工单变化、消息和事件整体回滚 |
| 非法状态转换 | M9 | 返回 `409`，原状态不变 |
| 分页、筛选、同时间记录 | M6、M8 | 排序确定，过滤不绕过权限 |
| AI 超时、非法枚举、截断、过时结果 | A1～A3 | 明确失败或标记，人工流程仍可工作 |
| Redis 阈值、并发、恢复和故障 | B1 | 正确返回 `429/503`，不无界重试 |

### 6.2 后续代码检查方法

Go 基础检查在项目根目录执行。竞态检测需要本机支持相应工具链。

```powershell
gofmt -l cmd internal tests scripts
go test -count=1 ./...
go vet ./...
go test -race -count=1 ./...
```

`gofmt -l` 无输出代表格式检查通过。开发时对修改过的 Go 文件使用 `gofmt -w`。检查失败时修复当前任务引入的问题。普通测试默认不执行带 `integration` 标签的用例。

真实集成测试按 [README](../README.md#宿主机-go-开发与测试) 设置 `DB_*`、`REDIS_*` 和 `TEST_DATABASE_NAME`。测试库必须为空、以 `_test` 结尾且不同于 `DB_NAME`，同一测试库串行使用。不得连接演示库或真实用户数据库。缺少依赖时明确报告未执行，CI 对应作业应失败。锁、事务与约束用真实 MySQL 验证。

| 验证范围 | 已有入口与前提 |
| --- | --- |
| 直接运行集成测试 | 配好上述环境后运行 `go test -tags=integration -count=1 -v ./tests/integration ./internal/ratelimit` |
| CI 与本地共用的独立数据库回归 | `pwsh -NoProfile -File ./scripts/test-integration.ps1`，只启动 MySQL 和 Redis，串行执行两轮并检查残表 |
| CI 与本地共用的浏览器回归 | 按 [README](../README.md#前端构建与浏览器回归) 构建前端并准备浏览器，执行 `pwsh -NoProfile -File ./scripts/test-integration.ps1 -Browser` |
| 隔离 Compose、Redis 停启、三角色浏览器及集成测试 | 按 README 准备前端依赖和浏览器，在根目录运行 `pwsh -NoProfile -File ./scripts/test-b1.ps1` |
| 统计卡片浏览器与迁移 | `pwsh -NoProfile -File ./scripts/test-b2.ps1`，附加 `-Benchmark` 才运行三档基准 |
| 停机与在途 AI 请求专项 | `pwsh -NoProfile -File ./scripts/test-b1.ps1 -B3`，该分支提前返回，需与普通流程分别执行 |

### 6.3 M1～M2 早期交付与环境记录

最初交付为三份规划文档；M1 已验收并推送。M2 的 Compose MySQL、数据库配置、GORM 连接池、独立迁移命令、编号 SQL 基线、readiness、纯 Go 测试和独立集成测试现已通过真实验收。以下早期环境受阻记录按历史保留，最终状态以 6.5 为准。

初次规划检查时目录只有 AGENTS.md，没有 Git 仓库、Go Module 或 README。发现 Go 命令可用，但命令查找未发现 Docker；这只说明当前命令环境情况，M2 前需重新确认 Docker Desktop/Compose，而非断言机器未安装 Docker。

M1 本地验收记录（2026-11-02，Windows，Go 1.27.0）：

- Gin v1.12.0 已锁定，模块路径已统一为 `github.com/Planck-code/SupportFlow-AI`。
- 已运行 gofmt；`gofmt -l cmd internal` 无输出。
- `go test -count=1 -v ./...`、`go vet ./...`、`go build ./cmd/api` 均成功。
- 实际启动构建产物，在默认 8080 和配置端口 9090 验证 HTTP `200`、精确健康 JSON、请求 ID 和请求日志。
- 实际验证 `PORT=0` 和端口占用，均记录错误并以退出码 1 退出；验证进程结束后已清理。
- Git 已初始化，origin 已配置；后续按每个任务验收后独立提交并推送当前分支的约定执行，不创建额外分支或强制推送。
- MySQL、JWT、Redis、AI 和前端未实现，也未执行相应测试。

启动与重复测试方法以根目录 README 为准。M2 当前环境再次检查未发现 Docker 命令或常见安装位置；没有安装系统软件。真实集成测试明确使用 `TEST_DATABASE_NAME` 配合 `DB_*`，而非另行提供测试 DSN；要求专用空库且以 `_test` 结尾。按 README 完成真实验收前保持未提交，停止在 M2，不进入 M3。

M2 本轮已执行且通过：gofmt、`go test -count=1 ./...`、`go vet ./...`、API 和迁移工具构建；集成测试仅使用 `-run '^$'` 检查编译。前台真实 HTTP 进程已验证数据库不可用时 healthz=200、readyz=503，以及迁移命令失败退出；这些检查不能代替 MySQL 成功连接与迁移验收。独立审查未发现阻断问题，并已采用独立清理 context 改进集成测试的失败后清理。

### 6.4 M2 真实数据库验收复查（2026-11-02）

本次未新增业务功能或修改 Go 代码，仅复查环境、运行检查并补充此记录。

- PATH、常见安装目录、安装记录、相关服务和进程中未发现可用的 Windows Docker；Compose 不可执行。WSL 存在 Ubuntu，但执行检查时提示首次初始化，已中止，没有进行系统初始化、软件安装或系统配置修改。
- 项目没有 `.env`，当前进程未设置 `DB_*`、`MYSQL_ROOT_PASSWORD` 或 `TEST_DATABASE_NAME`。样例中应用与 Compose 的默认端口均为 3306，用户名和库名映射一致，密码留空；这不代表实际数据库凭据已配置或验证。
- 实际运行 `go test -count=1 ./...`、`go vet ./...`、`go build ./cmd/api`、`go build ./cmd/migrate`，均通过。
- 实际运行 README 中的 `go test -tags=integration -count=1 -v ./tests/integration`，`TestDatabaseAndMigrations` 因未设置专用测试库而在入口失败，退出码 1；数据库连接、迁移和会话参数用例未执行，不能报告通过。
- 使用仅存在于验证进程环境中的测试配置启动真实 API：数据库不可用时 `/healthz` 返回 200 和精确健康 JSON，`/readyz` 返回 503 和请求 ID，响应没有连接细节。验证进程已停止，未生成真实密码配置文件。
- 容器启动与健康、真实 MySQL 连接、迁移 up/version/down/重新 up、正常及恢复后的 readiness 200 均未执行，仍为必要验收缺口。没有清理或删除任何数据库数据。
- `.env`、日志、缓存及两个 Windows 构建产物均被忽略。M2 未暂存、未提交、未推送，当前分支仍为 `master`，最后提交仍为 M1 的 `d9c5696`。

当时继续条件：提供可用 Docker + Compose、完成本地数据库凭据配置，再按 README 从容器启动开始执行完整验收。上述条件现已满足，最终验收见下节。

### 6.5 M2 最终真实验收（2026-11-02）

- 环境：Windows 11 + WSL 2，Docker Engine 29.9.2，Compose v5.6.1，Context `desktop-linux`。通过已安装程序的实际路径运行，没有安装软件或修改系统 PATH。
- 现有 `.env` 配置完整且已被忽略；保留密码，不打印其内容。首次启动因宿主机 3306 已被其他进程占用而失败，经检查 13306 可用，只修改本项目 `.env` 的 `DB_PORT=13306`，Go 配置与 Compose 映射保持一致，没有停止其他服务。
- Compose 配置检查及 `up -d --wait mysql` 成功，容器 `supportflowai-mysql-1` healthy。实际 MySQL 版本 8.4.13，非 root 应用账号连接成功。
- 开发库仅执行 up、version、重复 up，版本为 1、dirty=false。停机恢复后再次查询仍为版本 1、dirty=0。
- 专用测试库 `supportflow_m2_test` 先确认无表，再限定该库授权。真实执行 README 的 `go test -tags=integration -count=1 -v ./tests/integration`，`TestDatabaseAndMigrations` 通过；实际覆盖 MySQL Ping、GORM 查询、UTC/utf8mb4、up、重复 up、down 和重新 up。所有测试清理仅发生于专用测试库，开发库未执行 down。
- 同一真实 API 进程，在 MySQL 正常/停止/恢复三个阶段，healthz 分别为 200/200/200，readyz 分别为 200/503/200。恢复时没有重启 API。只停止和恢复 Compose 中本项目的 MySQL，未删除数据卷。
- gofmt 检查、`go test -count=1 ./...`、`go vet ./...`、`go build ./cmd/api`、`go build ./cmd/migrate` 均通过。
- 本轮应用代码无需修复；README 补充用户目录 Docker 的进程级 PATH 用法、端口冲突处理及真实验收结果，架构和产品文档同步状态。
- 验收后停止 API 测试进程，保留 MySQL healthy。M2 达到独立提交条件，按要求提交并推送现有 master；M3 未开始。提交及推送是否成功以实际 Git 命令结果为准。

### 6.6 M3 用户注册验收（2026-11-02）

- 基线为已推送的 M2 `21d611d`，未重新设计 M1/M2，不创建额外分支。
- 新增 000002 users up/down、Model、请求/响应 DTO、Users Repository、Registration Service、注册 Handler，并在 main/Router 手动组装。沿用现有 x/crypto 版本，bcrypt 成为直接依赖；只新增本任务实际需要的目录。
- 服务端固定普通用户角色；role 包括 null 均返回 400。邮箱规范化后校验；显示名按 Unicode 字符数校验；密码按字节限制且不 trim。所有未知存储错误返回安全 500；重复键以错误码/类型识别并返回 409，没有预查邮箱。
- 单元和 HTTP 测试覆盖成功、必填、错误类型、邮箱/显示名、密码短/72/73 字节及多字节边界、role 拒绝、DTO 白名单、错误响应与 request_id、存储错误脱敏。
- 独立测试库保留版本 1 基线验收，新增版本 2 up/down/重复 up/完整 down/up。每个测试先核对实际库名、与开发库不同及空库状态，结束时清理该库本次拥有的 users/schema_migrations，支持连续重跑。
- 真实 MySQL 注册测试通过：记录正确、bcrypt 可验证、大小写邮箱不能重复、直接插入大小写变体也被唯一索引拒绝、角色 CHECK、context 取消。8 个并发 HTTP 请求结果为 1 个 201、7 个 409，查询恰好 1 行。
- 真实 API 二进制连接专用测试库，网络 HTTP 验证创建 201、重复 409、非法 400、role=admin 400；查验实际记录为规范化邮箱、role=user、密码非明文且为 bcrypt 格式，未输出哈希。
- 开发库只做向上迁移到 2、dirty=false，没有执行 down 或写测试用户。外部 HTTP 验证数据仅存在于预先确认空的专用测试库，验收后已清理；MySQL 保持 healthy、验证 API 已停止。
- gofmt、`go test -count=1 ./...`、`go vet ./...`、`go build ./cmd/api`、`go build ./cmd/migrate`、完整真实 MySQL 集成测试均通过；不把 mock、编译或跳过计作数据库验收。
- README 补充接口规则、Postman 方法、调用流程、测试库清理说明和实测结果。当前停止在 M3，Git 提交及推送以实际命令结果为准。

### 6.7 M4 登录与 JWT 认证验收（2026-11-04）

- 基线保留 M3 `08684e3` 及随后 VS Code 配置 `d05407c`，在现有 master 实现；不改旧迁移、不增加业务表，版本保持 2。
- 增加 golang-jwt/jwt/v5 v5.3.1、JWT 配置与组件、登录 DTO/Service/Handler、认证中间件、me Handler；扩展用户 Repository 查询，复用注册邮箱规则、安全用户 DTO 和现有连接池。
- JWT_SECRET 至少 32 字节；本地随机值只写入已忽略的 .env。实际 API 进程验证缺失/过短密钥均拒绝启动。令牌固定签发 2 小时，仅含 sub/iat/exp；验证 HS256、签名、过期和签发时间及有效 sub。
- 登录不存在账号/错误密码使用统一 401；不存在账号也比较初始化的 dummy bcrypt hash，以减少耗时侧信道。数据库故障和异常存储哈希返回 500；认证成功后重新查询当前用户角色，不信任客户端 id/role。
- 普通测试实际覆盖参数/邮箱/密码字节边界、JWT 时间与算法、伪造签名、错误/重复 Header、无用户、当前用户、敏感响应及日志；固定时间测试不等待 2 小时。
- 真实 MySQL 集成测试全部通过，专用空库 supportflow_m2_test 内完成注册→登录→查用户→更新角色/名称→验证旧令牌读取新值→删除测试用户→验证 401；取消的 context 传递到查询。独立关闭真实 SQL 连接池后登录/me 均返回 500，healthz=200、readyz=503。
- 保留原有迁移 1/2 up/down、重复 up、完整 down/up、bcrypt 和 8 并发注册验收，未在开发库执行 down 或删除数据，测试清理仅限已核验空库中本次拥有的表。
- 实际 API 二进制连接专用测试库，通过网络 HTTP 验证注册 201、登录 200、带 JWT me 200、无 JWT me 401、错误密码 401；查验 MySQL bcrypt 记录与日志脱敏，healthz/readyz 为 200。API 已停止，专用测试库已清理，MySQL healthy。
- gofmt、go test -count=1 ./...、go vet ./...、go build ./cmd/api、go build ./cmd/migrate、go test -tags=integration -count=1 -v ./tests/integration 全部实际执行通过，无跳过数据库验收。
- README、ARCHITECTURE 同步配置/执行流程/Postman/实测说明，PRD 仅更新进度。完成后按要求独立提交并推送 master；提交哈希及推送结果以实际 Git 输出为准。停止于 M4，不进入 M5。
