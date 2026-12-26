# SupportFlow AI

SupportFlow AI 是一个 Go 单体客服工单系统。用户提交问题，客服认领、回复和解决，管理员负责分配与转派。AI 提供分类、摘要和回复草稿，由客服核对后发送。即使模型不可用，客服也能继续处理工单。

**当前进度**　MVP、AI 辅助与 Vue 工作台已验收。B1 登录限流、B2 管理员统计、B3 优雅停机已有隔离验证记录。数据库迁移到 `000006`。[B4.1 本地验收](docs/ROADMAP.md#b41-本地验收记录) 已在两次干净检出中各通过两轮。[B4.2 Go CI](#go-ci-与覆盖率) 已通过远端验收。[B4.3 迁移回归](#迁移回归) 已在正式 v6 和临时 v7 上验证。[B4.4 数据库回归](#mysql-与-redis-回归) 和 [B4.5 前端构建与浏览器回归](#前端构建与浏览器回归) 已接入 CI。

[快速启动](#从空环境启动-docker-演示) · [三角色操作](#三角色演示) · [验证命令](#验证命令) · [接口索引](#api-与-postman) · [常见问题](#常见问题) · [开发路线与实测](docs/ROADMAP.md)

```mermaid
flowchart LR
    Web[Vue 3 · Nginx] --> API[Gin · JWT]
    Client[Postman / PowerShell] --> API
    API --> Service[Service · 权限与事务]
    Service --> Repo[GORM Repository]
    Repo --> DB[(MySQL 8.4.13)]
    CLI[admin / migrate] --> DB
    API -->|登录限流| Redis[(Redis 7.4)]
    Service -->|事务提交后| AI[本地模拟器或模型 API]
```

转派、回复和状态变更都先锁定同一工单行，业务写入与操作事件在同一事务提交。模型等待期间释放数据库连接。详见 [架构](docs/ARCHITECTURE.md)、[需求](docs/PRD.md) 和 [MVP 开发笔记](docs/MVP-HISTORY.md)。

## 环境选择

| 目标 | 宿主机需要准备什么 |
| --- | --- |
| 从空库启动并用脚本验收三角色和模拟 AI 故障 | Git、Windows PowerShell 5.1 或 PowerShell 7、Docker Desktop 的 Linux 容器和支持 `up --wait` 的 Compose。Go、Node 和 Nginx 在镜像中，脚本无需浏览器 |
| 手动演示 Vue 工作台 | 在上述环境加一个浏览器。API 地址和网页地址端口不同 |
| 本地 Go 开发、单元测试和 vet | Go 1.27.0 或兼容版本。竞态检测还需支持的工具链。运行 API 和真实集成测试需 MySQL 和 Redis |
| 本地前端开发和构建 | Node.js 24、npm。Vite 联调需要可访问的 API |
| 独立 MySQL 与 Redis 集成回归 | Go、PowerShell 7.3+、Docker Linux 容器及支持 `up --wait --wait-timeout` 的 Compose |
| B4.5 浏览器回归 | 在独立数据库回归环境上增加 Node.js 24、npm 和浏览器。本地默认 Edge，CI 使用 Chromium |
| B1 浏览器和集成回归 | Windows、PowerShell 7.3+、Docker Desktop、Go、Node.js、npm 和已安装的 Edge。也可设 `$env:E2E_BROWSER='chrome'` 使用 Chrome |

## 从空环境启动 Docker 演示

以下操作使用合成数据和本地 `mock-ai`，无需供应商密钥。首次构建需要访问镜像源、Go 模块源和 npm。已检出仓库可跳过前两行。请在**同一个新 PowerShell 窗口、仓库根目录**依次执行。

```powershell
git -c core.autocrlf=false clone https://github.com/Planck-code/SupportFlow-AI.git
Set-Location SupportFlow-AI
docker version
docker compose version
```

### 1. 创建独立配置

示例占用回环地址的 `18080`（API）、`18081`（Web）、`13316`（MySQL）、`16379`（Redis）及子网 `172.30.71.0/28`。如有冲突，先选择空闲端口，或一起调整 `WEB_PROXY_SUBNET`、`WEB_PROXY_IP`、`API_PROXY_IP`。后续请求地址也要随端口调整。

下面为每次新验收分配独立项目名。`.env.demo` 由 Git 忽略，包含随机凭据，请勿分享。若文件已存在，请保留原配置并在干净检出中操作。按本流程保留的项目可从第 5 步恢复。

```powershell
$ErrorActionPreference = 'Stop'
function New-LocalSecret {
    $bytes = New-Object byte[] 36
    $rng = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $rng.GetBytes($bytes); [Convert]::ToBase64String($bytes) }
    finally { $rng.Dispose() }
}
$demoProject = 'supportflow-demo-' + [guid]::NewGuid().ToString('N')
$config = Get-Content .env.example | ForEach-Object {
    switch -Regex ($_) {
        '^(DB_PASSWORD|MYSQL_ROOT_PASSWORD|JWT_SECRET|REDIS_PASSWORD|AI_API_KEY)=$' { $Matches[1] + '=' + (New-LocalSecret); break }
        '^PORT='         { 'PORT=18080'; break }
        '^WEB_PORT='     { 'WEB_PORT=18081'; break }
        '^DB_PORT='      { 'DB_PORT=13316'; break }
        '^REDIS_PORT='   { 'REDIS_PORT=16379'; break }
        '^AI_BASE_URL='  { 'AI_BASE_URL=http://127.0.0.1:19090/v1'; break }
        '^AI_MODEL='     { 'AI_MODEL=local-demo'; break }
        default          { $_ }
    }
}
New-Item .env.demo -ItemType File -Value ((@("COMPOSE_PROJECT_NAME=$demoProject") + $config) -join [Environment]::NewLine) -ErrorAction Stop | Out-Null
```

### 2. 构建并显式迁移

Compose 优先使用进程中的同名变量。以下代码清除本窗口中与演示配置同名的变量，并从文件取回项目名。后续所有容器操作都用 `DemoCompose`，避免误连开发项目。只用 `config --quiet` 检查配置，完整展开会显示凭据。

```powershell
Get-Content .env.demo | ForEach-Object {
    if ($_ -match '^([A-Za-z_][A-Za-z0-9_]*)=') {
        Remove-Item -LiteralPath ("Env:" + $Matches[1]) -ErrorAction SilentlyContinue
    }
}
$demoProject = (Get-Content .env.demo | Select-String '^COMPOSE_PROJECT_NAME=').Line.Split('=')[1]
if ($demoProject -notmatch '^supportflow-demo-[a-f0-9]{32}$') { throw 'Unexpected demo project' }
function DemoCompose {
    docker compose -p $demoProject -f compose.yaml --env-file .env.demo --profile tools --profile demo @args
    if ($LASTEXITCODE -ne 0) { throw "Docker Compose failed ($LASTEXITCODE)" }
}
$demoProject
DemoCompose config --quiet
DemoCompose build api tools mock-ai web
DemoCompose up -d --wait mysql redis
DemoCompose run --rm tools up
DemoCompose run --rm tools version
```

确认版本为 `6`、`dirty=false` 后再继续。API 不自动迁移。`/readyz` 只检查 MySQL 连接，即使返回 200，也需要单独核对表结构版本。

### 3. 初始化管理员并启动服务

脚本验收用随机管理员密码，仅保存在当前会话的凭据对象中。要手动登录网页，可将第一行换成 `$password = Read-Host '管理员密码（8～72 字节）' -AsSecureString` 并记住输入值。只在新库初始化一次。

```powershell
$password = ConvertTo-SecureString (New-LocalSecret) -AsPlainText -Force
$admin = [PSCredential]::new('demo-admin@example.test', $password)
try {
    $env:STAFF_PASSWORD = $admin.GetNetworkCredential().Password
    DemoCompose run --rm -e STAFF_PASSWORD --entrypoint /app/admin tools -role admin -email $admin.UserName -display-name 'Demo Admin'
} finally {
    Remove-Item Env:STAFF_PASSWORD -ErrorAction SilentlyContinue
}
DemoCompose up -d --wait api mock-ai web
DemoCompose ps
(Invoke-WebRequest http://127.0.0.1:18080/healthz -UseBasicParsing).StatusCode
(Invoke-WebRequest http://127.0.0.1:18080/readyz -UseBasicParsing).StatusCode
(Invoke-WebRequest http://127.0.0.1:18081/ -UseBasicParsing).StatusCode
```

两个探针和网页均应返回 200。模型模拟器与 API 共用容器网络，`127.0.0.1:19090` 指向模拟器。`Redis` 停机时登录会返回 503，已经登录的用户仍能操作工单。

### 4. 验证工单闭环与 AI 故障

```powershell
$url = 'http://127.0.0.1:18080/api/v1'
./scripts/demo-mvp.ps1 -BaseUrl $url -AdminCredential $admin
./scripts/demo-ai.ps1 -BaseUrl $url -AdminCredential $admin -LocalMock -SimulateReview
```

| 脚本 | 成功时应看到什么 |
| --- | --- |
| [demo-mvp.ps1](scripts/demo-mvp.ps1) | 注册用户、管理员创建两名客服、客服认领、双向回复、解决、重开、再次解决和关闭。输出 `ClosedTicketId`、`TransferredTicketId`、`Messages=3`、`Events=10`。转派后原客服读取详情、消息和事件均为 404 |
| [demo-ai.ps1](scripts/demo-ai.ps1) | 首次分析在用户追问后过时，第二次分析得到不同 ID。模拟上游故障时 API 返回 502，客服通过普通消息接口回复成功，再解决、关闭。输出 `FirstRun`、`SecondRun`、`AgentMessage`、`FailureTicket` 和 `SimulatedReview=True` |

脚本遇到不符合预期的响应会报错。`-SimulateReview` 自动模拟客服编辑和确认，去掉该参数可以亲自编辑并输入 `SEND`。`-LocalMock` 只声明当前使用本地模拟器，不能替换 API 的模型地址。请勿对接真实模型或真实客户库运行演示脚本。

### 5. 清理并重跑

**临时验收**　仅在确认上面输出的随机项目属于本次空库演示后执行。下列命令删除该项目的容器、网络、卷、本地构建镜像和演示凭据文件，数据无法恢复。清理完成后从第 1 步重跑，第二次应产生新的项目名并通过同样的断言。

```powershell
DemoCompose down --volumes --rmi local
Remove-Item -LiteralPath .env.demo
Remove-Variable admin, password, config -ErrorAction SilentlyContinue
```

**保留演示数据**　需要保留数据时跳过上述删除命令，改用 `DemoCompose stop`。妥善保存 `.env.demo` 和手动设置的管理员密码。新窗口重新执行第 2 步载入函数，再执行 `DemoCompose up -d --wait api mock-ai web`。已有管理员无需再次初始化，调用脚本时省略 `-AdminCredential` 可交互输入凭据。

## 三角色演示

在清理前打开 [Vue 工作台](http://127.0.0.1:18081)，每个角色使用独立浏览器会话。管理员使用第 3 步设置的 `demo-admin@example.test` 和手动输入的密码。

1. **管理员**登录后打开「工作人员」，创建两名客服。**普通用户**注册并在「我的工单」提交问题。**客服 A**在「未分配队列」认领后才能打开详情。
2. 客服 A 生成建议。用户追加消息后刷新，旧建议应标记过时。客服重新分析、复制、编辑并发送，标记解决。用户可重开，或确认后关闭。
3. 新建标题恰为 `A3 synthetic provider outage` 的工单。客服认领并生成建议，看到分析失败后手写回复、解决，用户关闭。这里仅模拟模型故障。
4. 另建一张工单，管理员分配给 A 再转派给 B。A 刷新后失去访问权限，B 可查看详情。管理员可按运行 ID 查询分析，普通用户看不到 AI 面板。

[用户工单截图](docs/screenshots/user-tickets.png) · [客服对话与 AI 建议](docs/screenshots/agent-analysis.png) · [管理员列表](docs/screenshots/admin-tickets.png)

## 验证命令

以下均从仓库根目录执行。第 4 步两条脚本用于快速验收业务。需要真实浏览器及数据库回归时，另开 PowerShell 7 窗口执行下面的命令。脚本自行创建独立项目、动态端口、空测试库和临时账号，使用本地模拟器，退出时移除容器、网络与数据卷。

```powershell
Push-Location web
try {
    npm.cmd ci
    if ($LASTEXITCODE) { throw 'npm ci failed' }
    npm.cmd run build
    if ($LASTEXITCODE) { throw 'web build failed' }
} finally { Pop-Location }
pwsh -NoProfile -File ./scripts/test-b1.ps1
if ($LASTEXITCODE) { throw 'B1 failed' }
```

| 验证范围 | 命令及预期 |
| --- | --- |
| Go 基础检查 | `gofmt -l cmd internal tests scripts` 无文件名输出，`go test -count=1 ./...` 和 `go vet ./...` 成功。需要时另跑 `go test -race -count=1 ./...` |
| B4.4 数据库与限流回归 | `pwsh -NoProfile -File ./scripts/test-integration.ps1`。两轮均通过并且无残表，详见 [MySQL 与 Redis 回归](#mysql-与-redis-回归) |
| B4.5 前端构建与浏览器回归 | 在 `web` 安装依赖并构建后运行 `pwsh -NoProfile -File ./scripts/test-integration.ps1 -Browser`，详见 [五项验收](#前端构建与浏览器回归) |
| B1 浏览器与集成回归 | 上面完整命令应通过 Redis 停启、登录 429/503、三角色用例和两个带标签的 Go 测试包。默认使用 Edge，Chrome 用户先设置 `$env:E2E_BROWSER='chrome'` |
| B2 统计与迁移 | `pwsh -NoProfile -File ./scripts/test-b2.ps1`。独立运行统计卡片浏览器用例。附加 `-Benchmark` 才执行三档 SQL 基准 |
| B3 停机专项 | `pwsh -NoProfile -File ./scripts/test-b1.ps1 -B3`。分别验证正常排空与强制取消。此分支提前返回，需另外运行普通 B1 流程 |
| 手动连接独立测试库 | 见 [宿主机 Go 开发与测试](#宿主机-go-开发与测试)。普通 Go 测试不包含真实 MySQL 和 Redis 集成测试 |

若 Windows 上 `gofmt -l` 列出大量未编辑文件，先用 `git ls-files --eol cmd/api/main.go` 比较索引与工作区。`i/lf w/crlf` 表示检出时发生了换行转换。可在按快速启动命令检出的 LF 副本中复核，避免批量改写源文件。

## Go CI 与覆盖率

[Go CI](https://github.com/Planck-code/SupportFlow-AI/actions/workflows/go.yml) 在推送、拉取请求或手动触发时运行。[工作流](.github/workflows/go.yml) 从 `go.mod` 读取 Go 版本。在 Ubuntu 上，`Go checks and builds` 与 `MySQL and Redis regression` 两个作业独立运行。前者依次检查格式、vet、普通测试、竞态，再分别构建 `api`、`admin` 和 `migrate`。任一步失败，该作业的后续检查停止。构建只验证能否生成二进制文件，不发布程序。

在干净的 LF 检出中，可以从仓库根目录用 PowerShell 复核。需要 Go、已启用的 CGO 和支持竞态检测的 C 编译器，无需 MySQL、Redis、Node.js 或模型密钥。

```powershell
$unformatted = gofmt -l .
if ($LASTEXITCODE -ne 0 -or $unformatted) { $unformatted; throw 'gofmt failed' }
go vet ./...
if ($LASTEXITCODE) { throw 'go vet failed' }
go test -count=1 -coverprofile coverage.out ./...
if ($LASTEXITCODE) { throw 'go test failed' }
go tool cover -func coverage.out
if ($LASTEXITCODE) { throw 'coverage failed' }
go test -race -count=1 ./...
if ($LASTEXITCODE) { throw 'race check failed' }
go build -trimpath -o ./bin/ ./cmd/api ./cmd/admin ./cmd/migrate
if ($LASTEXITCODE) { throw 'build failed' }
```

在运行摘要查看普通测试的语句覆盖率，或下载 `go-coverage`（保留 14 天）。`coverage.md` 说明统计范围，`functions.txt` 列出函数覆盖率，`coverage.out` 可用 `go tool cover -html coverage.out` 在对应提交中查看。普通测试只统计测试进程中的执行路径。[集成测试](tests/integration/live_api_test.go) 单独构建并启动 API，集成作业启用 `integration` 标签，其结果单列。普通测试报告没有采集该子进程的覆盖率。竞态检测单独执行。

## MySQL 与 Redis 回归

在仓库根目录执行与 GitHub Actions 的 `MySQL and Redis regression` 作业相同的命令。

```powershell
pwsh -NoProfile -File ./scripts/test-integration.ps1
```

[脚本](scripts/test-integration.ps1) 使用独立的 Compose 项目和随机凭据，仅启动 MySQL 8.4.13 与 Redis 7.4。它从 `.env.example` 读取默认配置，使用动态回环端口、独占的 `_test` 库和隔离的 Redis 实例。测试进程各自使用随机限流命名空间。无需开发库、模型密钥、Node.js 或浏览器。

依赖健康后，在同一空库连续运行两轮 `go test -tags=integration -count=1 -p 1 -parallel 1 -v ./tests/integration ./internal/ratelimit`。测试包和测试用例串行执行，认领等用例内部仍会发起并发请求。每轮须通过迁移、并发认领、回复回滚、AI 转派、Unicode 登录限流和 Redis 窗口六项检查。用例缺失、跳过、失败或存在残表都会使作业失败。

在 [Actions](https://github.com/Planck-code/SupportFlow-AI/actions/workflows/go.yml) 的运行摘要查看每轮结果和 `MySQL residual tables = 0`，在作业日志定位具体失败。连接超时时先查看 Docker 和两个容器的健康状态。退出时脚本在 `finally` 中移除本次项目的容器、网络和卷。验收记录见 [B4.4](docs/ROADMAP.md#b44-数据库与限流回归验收记录)。

## 前端构建与浏览器回归

在仓库根目录用 PowerShell 7.3+ 运行。准备 Go、Docker Compose、Node.js 24、npm 和 Edge。使用 Chrome 时先设置 `$env:E2E_BROWSER='chrome'`。

```powershell
Push-Location web
try {
    $npm = if ($IsWindows) { 'npm.cmd' } else { 'npm' }
    & $npm ci
    if ($LASTEXITCODE) { throw 'npm ci failed' }
    & $npm run build
    if ($LASTEXITCODE) { throw 'npm run build failed' }
} finally { Pop-Location }
pwsh -NoProfile -File ./scripts/test-integration.ps1 -Browser
```

[CI 作业](.github/workflows/go.yml) `Web build and browser checks` 在 Ubuntu 上用锁定的 `playwright-core` 安装 Chromium，设置 `E2E_BROWSER=chromium`。脚本先检查 `web/dist` 和浏览器能否启动。找不到浏览器时会报 `Cannot launch browser`，请检查浏览器是否已安装及 `E2E_BROWSER` 的值。

脚本只为 MySQL 和 Redis 启动独立容器。Go 测试启动临时 API 和本地模拟模型，Vite 预览生产构建并代理 API 请求，无需配置模型密钥。脚本开启 `B2_BROWSER=1`，验证三角色工单流程、登录 429、统计卡片筛选和旧响应覆盖保护，最后停止本次 Redis，验证登录 503。五项结果在 Actions 摘要中单列，缺失或跳过都会失败。验收记录见 [B4.5](docs/ROADMAP.md#b45-前端构建与浏览器验收记录)。

## Vue 工单工作台

本地开发时，启动宿主机 Go API 后在 `web` 目录执行 `npm ci`，设置 `$env:API_PROXY_TARGET = 'http://127.0.0.1:8080'` 后运行 `npm run dev`，访问 Vite 输出的地址。生产构建单独运行 `npm run build`。Docker 部署由 Nginx 托管网页，同源 `/api/` 请求转给 API。Nginx 上游读取等待 55 秒，浏览器生成建议时等待 60 秒。

**浏览器回归。** 在隔离模拟环境设置进程变量 E2E_URL（网页回环地址）、E2E_ADMIN_EMAIL、E2E_ADMIN_PASSWORD、E2E_LOCAL_MOCK=1 和 E2E_MODEL（默认 local-demo），在 web 目录执行 `npm run test:e2e`。测试使用已安装的 Edge；可用 E2E_BROWSER=chrome 选择 Chrome。每轮创建独立账号、工单及演示消息。E2E_SCREENSHOTS 可指定截图目录。真实 DeepSeek 验收单独通过 Go API 执行。

## B3 服务运行可靠性

API 收到 Windows 控制台中断或 Linux SIGTERM 后，关闭监听器并等待已接收的请求。默认总退出预算为 45 秒。前 40 秒允许在途请求完成；超过宽限期时取消请求 Context、关闭 HTTP 连接，再给事务回滚和 AI 终态处理最多 4 秒，最后预留 1 秒关闭依赖。正常排空后立即释放 AI 空闲连接、Redis 客户端及 MySQL 连接池。监听失败、资源关闭失败或总预算耗尽时进程返回非零。Compose 给 API 60 秒停止时间。自定义部署也应让容器停止等待时间大于应用总预算。

| API 环境变量 | 默认值 | 用途和约束 |
|---|---|---|
| HTTP_READ_HEADER_TIMEOUT | 5s | 读完请求头，须小于等于完整读取预算 |
| HTTP_READ_TIMEOUT | 10s | 从连接开始读取请求头和正文，最大 10s |
| HTTP_WRITE_TIMEOUT | 40s | HTTP/1 响应写入期限，最大 50s，含读取正文、处理业务的时间 |
| HTTP_IDLE_TIMEOUT | 60s | 等待同一连接的下一个请求 |
| DB_QUERY_TIMEOUT | 2s | 单次仓储操作或整个事务，共享池等待、SQL 和锁等待预算，上限 2s |
| SHUTDOWN_TIMEOUT | 45s | 应用总退出预算，须大于 5s 且不超过 55s |

以上均要求正的 Go duration，配置错误会阻止 API 启动。admin、migrate 和工具容器单独读取所需配置。驱动连接及读写仍由 `DB_TIMEOUT` 控制。普通业务 Context 从 HTTP 请求派生，总预算 10 秒。客户端取消或更早的截止时间沿 Service 和 GORM 传递。套接字读写期限只约束网络 I/O，查询与模型调用靠各自的 Context 停止。bcrypt 等同步计算只能在返回后继续检查取消状态。

AI POST 单独计时。写入期限的下限为请求读取预算 + 两次查询预算（认证和快照事务）+ 20 秒模型上限 + 3 秒终态写入与权限回读 + 1 秒响应余量。按默认值下限为 38 秒。模型调用在快照事务提交后执行一次；`AI_TIMEOUT` 可设为大于 0、最多 20 秒。无效 AI 配置仅停用生成。模型结束后的独立 Context 让请求断开后仍有机会保存终态。Nginx 上游读取等待 55 秒；浏览器普通请求等待 15 秒，AI POST 等待 60 秒。数据库超时返回 `504 database_timeout`，模型超时返回 `504 ai_timeout`。超时或断线时写入结果可能不确定，应先刷新工单、事件或已知运行记录再决定下一步。

API 与 Nginx 限制单个请求体为 128 KiB。最长标题 120 个字符和正文 10000 个字符即使全部使用 JSON UTF-16 代理对转义，也只占 121440 字节，余量可容纳字段名等 JSON 结构。超限返回 `413 body_too_large`。API 同样检查未声明长度的分块请求。登录限流每次检查保留独立的 1 秒上限，包括账号排序权重查询及 Redis 访问。健康检查沿用 `/healthz` 和 `/readyz`；后者检查 MySQL，排空期间仍能送达的就绪请求返回 503。

## B2 管理员工单统计

管理员访问 `GET /api/v1/admin/ticket-stats` 可一次取得 `total`、`open`、`in_progress`、`resolved`、`closed`。支持 `category` 和 `assignee_id`，或用 `unassigned=true` 筛选未分配工单。卡片保留当前分类和负责人范围，切换状态只刷新列表。空范围显示 0，统计不可用时显示破折号。普通用户与客服沿用各自有权访问的列表。

迁移 000006 增加工单时间排序索引。可从项目根目录执行 `pwsh -NoProfile -File ./scripts/test-b2.ps1 -Benchmark`，在独立 MySQL 容器中复现迁移、HTTP 及浏览器检查和三档数据基准。环境要求、实际执行计划和测量值见 [B2 性能分析](docs/B2-PERFORMANCE.md)。

## B1 登录限流

生成独立随机 `REDIS_PASSWORD` 并配置到隔离环境。宿主机 Go 进程读取 `REDIS_HOST`（默认 127.0.0.1）、`REDIS_PORT`（默认 6379）和同一密码。Compose API 固定连接 `redis:6379`；Redis 仅发布到宿主机回环地址。使用 `docker compose up -d --wait mysql redis` 启动登录所需的依赖。

| 参数 | 默认值 | 用途与有效范围 |
|---|---|---|
| LOGIN_IP_LIMIT / LOGIN_ACCOUNT_LIMIT | 30 / 5 | 两个维度各自每窗口允许 1～100000 次 |
| LOGIN_LIMIT_WINDOW | 60s | 1s～24h，每个标识从首次请求起算 |
| LOGIN_LIMIT_NAMESPACE | default | 1～64 个英文字母、数字、下划线或连字符；同一部署的 API 副本共用 |
| TRUSTED_PROXIES | 空 | 宿主机 API 默认只使用连接地址，可指定逗号分隔的受控代理 IP 或 CIDR |
| WEB_PROXY_SUBNET / WEB_PROXY_IP / API_PROXY_IP | 172.30.71.0/28、.2、.3 | Compose 专用子网及固定地址，并行部署须选择互不重叠的网段和空闲端口 |

登录返回 429 时，页面显示 `Retry-After` 建议等待的秒数。503 表示无法确认限流状态。两种情况均保留已有会话，由用户主动重试。Redis 无持久化，重启会丢失短期额度。

Redis 启动脚本以 redis 用户在 /data/login-acl 中生成 ACL，再以同一用户运行 Redis。账号计数键采用 MySQL 邮箱排序权重的摘要。修正版已通过[隔离复验](docs/ROADMAP.md#b1-redis-登录限流复验)。运行命令见[验证命令](#验证命令)。脚本可通过 `-ProxySubnet`、`-WebIP` 和 `-ApiIP` 选择空闲网段。

## A1 模型调用组件

`internal/ai` 支持非流式 Chat Completions。API 启动时尝试加载配置并构造一个共享客户端。只在当前负责客服主动触发工单分析时联系模型。配置留空或校验失败时，注册、工单操作、健康检查和 AI 历史查询仍可使用。

| 环境变量 | 含义 |
|---|---|
| `AI_BASE_URL` | 供应商给出的 HTTPS 基址，保留其版本前缀。例如 `https://provider.example/v1` 会请求 `/v1/chat/completions`。已有完整端点时直接使用，末尾斜杠可省略。仅回环地址允许 HTTP |
| `AI_API_KEY` | 运行时 Bearer 密钥。宿主机可按 A3 隐藏输入。Compose 只将模型配置传入 API 容器。禁止写入前端、示例文件和 Git |
| `AI_MODEL` | 供应商模型标识 |
| `AI_TIMEOUT` | 正的 Go duration，上限和默认值均为 20 秒；调用者更早取消或到期时提前结束 |

测试命令为 `go test -count=1 -v ./internal/ai/... ./internal/config`。协议测试在本机用 `httptest` 启动模拟供应商；业务测试可注入 `aitest.Fake`。真实供应商验收记录见 [A3](docs/ROADMAP.md#a3-deepseek-真实验收记录)。超时、取消、网络、HTTP 状态和非法输出的判断方式见[架构说明](docs/ARCHITECTURE.md#71-a1-模型通信)。

## A2 工单分析与 Postman 验收

先执行迁移 `up`，用 `version` 确认版本 6、`dirty=false`。在宿主机使用两个 PowerShell 窗口，可以用固定响应复现完整流程。

1. 在第一个窗口运行 `go run ./scripts/mock-ai`。它监听本机 `127.0.0.1:19090`，返回固定的分类、摘要和回复建议。
2. 在第二个窗口按下文「宿主机 Go 开发与测试」导入 MySQL、Redis 和 JWT 环境变量，再运行下列命令。此处用宿主机 API，使两个进程共享本机回环地址。

```powershell
$env:AI_BASE_URL = 'http://127.0.0.1:19090/v1'
$env:AI_MODEL = 'local-demo'
$env:AI_API_KEY = [guid]::NewGuid().ToString('N')
go run ./cmd/api
```

3. 在 Postman 中让用户创建工单、客服认领。使用该客服的 Bearer Token，向 `/api/v1/tickets/:id/ai-runs` 发送无正文的 POST。预期 201，响应中有 `id`、`status=succeeded`、`input_snapshot_id`、`input_truncated` 和 `result` 的三个字段。
4. 复制响应头 `Location` 的相对路径，在同一 API 上发送 GET。管理员和当前负责人可读。转派后，旧客服 GET 得到 404，新客服 GET 得到 200。普通用户访问这两个接口均得到 403。
5. 停止模拟服务、保持 API 运行，再以当前负责客服触发一次。连接失败返回 502，错误体含 `code/message/request_id`。按响应头 `Location` 查询，可看到 `failed`、`error_category=network`、`finished_at` 和空结果。模型超时返回 504。AI 配置缺失时返回 503，此时不会创建调用记录。

仅复现自动验收时，配置下文的独立空测试库后执行 `go test -tags=integration -count=1 -v -run '^TestAIRunsLiveMySQL$' ./tests/integration`。测试自行启动可暂停、可返回错误的本地供应商和真实 API 进程。真实供应商的历史验证见 [A3](docs/ROADMAP.md#a3-deepseek-真实验收记录)。

## A3 人工使用 AI 建议

POST 分析完成后和 GET 历史详情均返回布尔值 `is_stale`。客服使用建议前检查 `status == "succeeded"` 且 `is_stale == false`。运行中和失败的记录没有可用建议。工单有新消息时，重新分析会创建新记录。旧版 `v1:` 记录可继续查询，统一标为过时。

**本地模拟演示**使用独立演示库和合成账号。沿用上面的宿主机配置，先以 `go run ./scripts/mock-ai -demo-outage` 启动模拟供应商，再以 `AI_MODEL=local-demo` 和回环地址启动 API。先在演示库初始化管理员。示例假设宿主机 API 监听 8080。

```powershell
$url = 'http://127.0.0.1:8080/api/v1'
.\scripts\demo-ai.ps1 -BaseUrl $url -LocalMock
```

脚本提示输入管理员凭据，每次创建新的演示账号及两张工单。第一张演示用户补充消息、旧结果过时、重新分析。客服阅读摘要与建议后输入自己编辑的正文，再键入 `SEND`。脚本发送前再次查询建议，使用当前客服令牌向普通消息接口提交。第二张合成工单触发模拟供应商的预设故障，再演示人工回复、解决与关闭。记录保留在演示库。自动验收可追加 `-SimulateReview`，输出会标明这次编辑和确认由脚本模拟。仅在 API 已连接本地模拟器时使用 `-LocalMock`。

**Postman 手动操作**沿用 A2 的 Bearer Token 和空 POST。在客服认领后触发分析，保存 `Location`。以用户身份向 `/tickets/:id/messages` 提交一条补充说明，再以客服身份 GET 原记录，应看到原结果及 `is_stale=true`。重新 POST 分析并 GET 新记录，核对新 ID、三个建议字段和 `is_stale=false`。阅读并编辑建议后，以客服令牌向 `POST /api/v1/tickets/:id/messages` 提交 `{"content":"人工核对并编辑后的回复"}`，核对 201 及 `author_id`。过时判断反映最近一次读取时的工单内容。

### 使用 DeepSeek 进行单次验收

已通过 [A3 真实供应商验收](docs/ROADMAP.md#a3-deepseek-真实验收记录)。真实分析会将工单标题、描述和最近的消息发送给 DeepSeek，可能产生费用。演示时只使用合成数据。普通测试、浏览器回归和 `demo-ai.ps1` 继续使用本地模拟服务。

## API 与 Postman

健康接口位于根路径。其余接口统一以 `/api/v1` 为前缀，登录后将 `access_token` 填入 Postman 的 Authorization → Bearer Token。

| 方法与路径 | 使用者与用途 |
|---|---|
| `GET /healthz`、`GET /readyz`（根路径） | 进程存活、数据库就绪 |
| `POST /auth/register`、`POST /auth/login` | 公开注册普通用户、登录 |
| `GET /users/me` | 查询当前身份 |
| `POST /admin/staff`、`GET /admin/agents` | 管理员创建工作人员、查询可分配客服 |
| `GET /admin/ticket-stats` | 管理员查询各状态工单数，支持分类和负责人范围筛选 |
| `POST /tickets` | 普通用户创建工单 |
| `GET /tickets`、`GET /tickets/:id`、`GET /tickets/:id/events` | 用户查自己提交的工单，客服查当前负责的工单，管理员查全部 |
| `GET /tickets/queue`、`POST /tickets/:id/claim` | 客服查看未分配摘要、认领 |
| `PUT /tickets/:id/assignee` | 管理员首次分配或转派，参数为数字 `assignee_id` |
| `GET /tickets/:id/messages`、`POST /tickets/:id/messages` | 按工单归属读取。所属用户和当前客服可在可回复状态发送文字 |
| `PATCH /tickets/:id/priority` | 处理中由当前客服或管理员设置 `normal/high` |
| `POST /tickets/:id/resolve` | 当前客服解决处理中工单 |
| `POST /tickets/:id/reopen` | 所属用户重开已解决工单 |
| `POST /tickets/:id/close` | 所属用户或管理员关闭已解决工单 |
| `POST /tickets/:id/ai-runs` | 当前负责客服触发处理中的工单分析，空正文或 `{}` |
| `GET /tickets/:id/ai-runs/:run_id` | 当前负责客服或管理员查询运行记录，所有工单状态均可读取 |

手动演示时，用户先提交 `{"title":"登录问题","description":"重置密码后仍无法登录"}`，保存返回的 ID。切换客服令牌发送空 POST 到 `/claim`，双方用 `{"content":"已经重试"}` 回复。客服提交 `{"priority":"high"}` 并解决，用户重开后补充消息，客服再次解决，最后由用户关闭。用 `GET /tickets/:id/events` 对照事件顺序。分角色的请求和预期错误码见 [Postman 分步操作](docs/MVP-HISTORY.md#m9-工单处理闭环)。

## 宿主机 Go 开发与测试

使用与 go.mod 兼容的 Go 1.27 或更新版本。已有开发环境继续使用原项目名、根目录 `.env` 和原卷。首次可复制 `.env.example` 到 `.env`，分别生成 `DB_PASSWORD`、`MYSQL_ROOT_PASSWORD`、`JWT_SECRET` 和 `REDIS_PASSWORD`。设置 `DB_HOST=127.0.0.1` 和空闲的宿主机 `DB_PORT`（例如 13306）。在新的 PowerShell 窗口从项目根目录运行以下命令。Go 进程读取进程环境，Compose 自行读取 env 文件。

```powershell
Get-Content .env | ForEach-Object {
    if ($_ -match '^([A-Za-z_][A-Za-z0-9_]*)=(.*)$') {
        [Environment]::SetEnvironmentVariable($Matches[1], $Matches[2], 'Process')
    }
}
docker compose up -d --wait mysql redis
go run ./cmd/migrate up
go run ./cmd/migrate version
go run ./cmd/api
```

宿主机启动 API 时，`PORT` 决定 Go 的实际监听端口。默认 HTTP 地址为 `http://127.0.0.1:8080`。VS Code F5 或已有的 `scripts/run-go.ps1` 也可导入本地配置。[VS Code 启动说明](docs/MVP-HISTORY.md#vs-code-f5-启动本地开发推荐)

```powershell
gofmt -l cmd internal tests scripts
go test -count=1 ./...
go vet ./...
go build ./cmd/api
go build ./cmd/admin
go build ./cmd/migrate
```

**真实 MySQL 和 Redis 集成测试**　可用 [独立回归脚本](#mysql-与-redis-回归) 自动创建并回收环境。手动运行时，请在独立测试实例中准备专用空库，导入对应的 `DB_*` 和 `REDIS_*` 配置。示例沿用样例账号 `supportflow`，在该测试项目中交互输入 MySQL root 密码。

```powershell
docker compose exec mysql mysql -uroot -p --execute "CREATE DATABASE supportflow_m2_test CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci; GRANT ALL PRIVILEGES ON supportflow_m2_test.* TO 'supportflow'@'%';"
$env:TEST_DATABASE_NAME = 'supportflow_m2_test'
go test -tags=integration -count=1 ./tests/integration ./internal/ratelimit
```

测试库名必须区别于 `DB_NAME`、以 `_test` 结尾且库中无表。集成测试会在该库运行迁移、启动真实 API 并检查权限、回滚及并发，结束时清理测试表。

### 迁移回归

在已配置的独占空测试库中，从仓库根目录执行下列命令。也可以用上面的 [B1 隔离脚本](#验证命令) 自动准备环境。

```powershell
go test -tags=integration -count=1 -v -run '^TestDatabaseAndMigrations$' ./tests/integration
```

[迁移测试](tests/integration/database_test.go) 和 [B1](scripts/test-b1.ps1) 从检出目录 `migrations/` 的 `编号_名称.up.sql` 读取数字版本，核对数据库已到最大编号且 `dirty=false`。新增表时成对提交 `.up.sql` 与 `.down.sql`。同一版包含多张表时，回退脚本要先删除引用其他表的子表，再删除父表。

测试会逐版升级，在 v5 插入合成数据，检查 v6 索引和关联数据，验证重复升级、逐版回退和重新升级。结束时按版本倒序回退，最后移除迁移元数据并确认零残表。若迁移失败或遇到脏版本，先排查该独立测试库，禁止强制改版本。性能对照仅比较 [B2 的 v5 与 v6](docs/B2-PERFORMANCE.md)。[B4.3 实测](docs/ROADMAP.md#b43-迁移回归验收记录) 中的 v7 仅存在于临时副本。

## 常见问题

| 现象 | 检查方法 |
|---|---|
| 宿主机端口绑定失败 | 在所用 env 文件调整 `PORT` 或 `DB_PORT`，重新运行 Compose，客户端同步使用新地址。容器内仍用 8080 和 3306 |
| 镜像拉取或模块下载失败 | 核对 Docker Desktop 已运行、Linux 引擎与代理可达，分别尝试 `docker pull golang:1.27-alpine`、`docker pull alpine:3.23`、`docker pull mysql:8.4.13`。检查 BuildKit 对 Go 模块代理的连通性，恢复后重试构建 |
| API 因 JWT_SECRET 退出 | `DemoCompose logs api` 查看配置错误。设置至少 32 字节的随机值，排查当前 shell 中覆盖文件的同名变量，再执行 `DemoCompose up -d --wait redis api` |
| 就绪返回 503 | `DemoCompose ps` 与 `DemoCompose logs mysql` 检查 MySQL 健康状态、账号及连接地址。API 存活时 `/healthz` 仍返回 200 |
| readyz 为 200，但注册或查询返回 500 | readyz 只 Ping 数据库。先运行 `DemoCompose run --rm tools version`。若 dirty=true，停止并核对失败迁移和实际结构。若缺迁移且未处于 dirty 状态，执行 `DemoCompose run --rm tools up` 后复核版本 6 |
| 修改 env 密码后连接失败 | MySQL 初始化变量只在空卷生效。恢复此卷对应的凭据，或通过已有授权账号显式轮换数据库密码并同步应用配置 |
| 环境与预期不一致 | 核对 `-p`、`-f`、`--env-file`、当前 shell 变量和实际映射端口。校验配置使用 `config --quiet`；完整展开会包含凭据 |

[M10 Docker、网络与持久化实测](docs/ROADMAP.md#m10-可复现交付)。
