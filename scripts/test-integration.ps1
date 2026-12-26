#requires -Version 7.3
# Run in a fresh pwsh process. Only the two disposable data services are started.
param([switch]$Browser)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
Set-Location (Split-Path -Parent $PSScriptRoot)

$id = [guid]::NewGuid().ToString('N')
$project = "supportflow-integration-$id"
$env:TEST_DATABASE_NAME = "supportflow_${id}_test"
$env:DB_NAME = $env:TEST_DATABASE_NAME  # MySQL image initializes this schema on first boot.
$env:DB_USER = 'supportflow'
$env:DB_PASSWORD = [guid]::NewGuid().ToString('N')
$env:MYSQL_ROOT_PASSWORD = [guid]::NewGuid().ToString('N')
$env:REDIS_PASSWORD = [guid]::NewGuid().ToString('N')
$env:LOGIN_LIMIT_NAMESPACE = "ci-$id"
$env:DB_HOST = $env:REDIS_HOST = '127.0.0.1'
$env:DB_PORT = $env:REDIS_PORT = '0'
$env:B2_BROWSER = '0'

function Invoke-Compose {
    docker compose -f compose.yaml --env-file .env.example -p $project @args
}

function Write-Report([string]$Line) {
    Write-Host $Line
    if ($env:GITHUB_STEP_SUMMARY) {
        Add-Content -LiteralPath $env:GITHUB_STEP_SUMMARY -Value $Line -Encoding utf8
    }
}

function Assert-EmptySchema {
    $row = Invoke-Compose exec -T mysql sh -ec 'MYSQL_PWD="$MYSQL_PASSWORD" mysql -N -B -u"$MYSQL_USER" "$MYSQL_DATABASE" -e "SELECT DATABASE(), COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE()"'
    if ($row -cne "$env:TEST_DATABASE_NAME`t0") {
        throw 'Unexpected MySQL schema or leftover tables'
    }
    Write-Report 'MySQL residual tables = 0'
}

function Invoke-BrowserTests([string]$Filter, [string[]]$Cases) {
    $labels = @{
        workspace = '三角色工单与 AI 建议'
        login429  = '登录 429 与等待秒数'
        login503  = 'Redis 停机时登录 503'
        filters   = '统计卡片筛选'
        stale     = '旧响应覆盖保护'
    }
    $passed = @{}
    go test '-tags=integration,browser' -count=1 -p 1 -parallel 1 -v -run $Filter ./tests/integration |
        ForEach-Object {
            Write-Host $_
            if ($_ -cmatch 'browser PASS (\w+)$') {
                $passed[$Matches[1]] = $true
            }
            if ($_ -cmatch 'model requests: (\d+) loopback, (\d+) external$') {
                Write-Report "- 模型请求：本地模拟 $($Matches[1]) 次，真实模型 $($Matches[2]) 次。"
            }
        }
    foreach ($name in $Cases) {
        if (!$passed[$name]) { throw "Missing or skipped browser case: $name" }
        Write-Report "- PASS $($labels[$name]) ($name)"
    }
    Assert-EmptySchema
}

if ($Browser) {
    Push-Location web
    try {
        if (!(Test-Path -LiteralPath dist/index.html)) { throw 'Run npm ci and npm run build in web first' }
        node --input-type=module -e "import { launchBrowser } from './tests/browser.js'; const b = await launchBrowser(); console.log('Browser:', b.version()); await b.close()"
    } finally { Pop-Location }
}

$required = [ordered]@{
    TestDatabaseAndMigrations = '迁移与回退'
    TestAssignmentLiveMySQL   = '并发认领'
    TestMessagesLiveMySQL     = '回复回滚'
    TestAIRunsLiveMySQL       = 'AI 转派'
    TestLoginLimitLive        = 'Unicode 登录限流'
    TestRedisWindow           = 'Redis 窗口'
}

try {
    Write-Host "Starting MySQL and Redis in $project"
    Invoke-Compose up -d --wait --wait-timeout 120 mysql redis
    $env:DB_PORT = ((Invoke-Compose port mysql 3306) -split ':')[-1]
    $env:REDIS_PORT = ((Invoke-Compose port redis 6379) -split ':')[-1]
    $env:DB_NAME = 'unused_application_schema'
    Assert-EmptySchema
    if ($Browser) {
        Write-Report '### Web · Browser checks'
        $env:B2_BROWSER = '1'
        Invoke-BrowserTests '^(TestWorkspaceBrowser|TestTicketStatsHTTP)$' @('workspace', 'login429', 'filters', 'stale')
        Invoke-Compose stop redis
        if (Invoke-Compose ps -q --status running redis) { throw 'Redis is still running' }
        Invoke-BrowserTests '^TestRedisOutageBrowser$' @('login503')
        return
    }
    foreach ($round in 1, 2) {
        Write-Report "### MySQL + Redis · Round $round"
        $passed = @{}
        # Keep packages and tests serial. Concurrency inside the lock tests is intentional.
        go test -tags=integration -count=1 -p 1 -parallel 1 -v ./tests/integration ./internal/ratelimit |
            ForEach-Object {
                Write-Host $_
                if ($_ -cmatch '^--- PASS: (\w+) ') { $passed[$Matches[1]] = $true }
            }
        foreach ($test in $required.Keys) {
            if (!$passed[$test]) { throw "Missing or skipped integration test: $test" }
            Write-Report "- PASS $($required[$test]) ($test)"
        }
        Assert-EmptySchema
    }
} finally {
    Invoke-Compose down --volumes
}
