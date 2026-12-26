#requires -Version 7
param([switch]$Benchmark)
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
Set-Location (Split-Path -Parent $PSScriptRoot)

# Run in a fresh pwsh process. Docker owns only this random container and its anonymous volume.
$name = 'supportflow-b2-' + [guid]::NewGuid().ToString('N')
$env:MYSQL_DATABASE = $env:TEST_DATABASE_NAME = 'supportflow_b2_test'
$env:DB_NAME = 'unused_app_schema'
$env:MYSQL_USER = $env:DB_USER = 'b2test'
$env:MYSQL_PASSWORD = $env:DB_PASSWORD = [guid]::NewGuid().ToString('N')
$env:MYSQL_ROOT_PASSWORD = [guid]::NewGuid().ToString('N')
$env:DB_HOST = '127.0.0.1'
$created = $false
try {
    docker run --rm -d --name $name -p '127.0.0.1::3306' -e MYSQL_DATABASE -e MYSQL_USER -e MYSQL_PASSWORD -e MYSQL_ROOT_PASSWORD mysql:8.4.13 | Out-Null
    $created = $true
    $env:DB_PORT = ((docker port $name '3306/tcp') -split ':')[-1]
    $ready = $false
    for ($i=0; $i -lt 90; $i++) {
        try {
            docker exec $name sh -ec 'MYSQL_PWD="$MYSQL_PASSWORD" mysql --protocol=tcp -h127.0.0.1 -u"$MYSQL_USER" "$MYSQL_DATABASE" -e "SELECT 1"' 2>$null | Out-Null
            if ($LASTEXITCODE -eq 0) { $ready = $true; break }
        } catch { }
        Start-Sleep -Seconds 1
    }
    if (!$ready) { throw 'Disposable MySQL instance did not become ready.' }
    Push-Location web
    try {
        $npm = if ($IsWindows) { 'npm.cmd' } else { 'npm' }
        & $npm ci
        & $npm run build
    } finally { Pop-Location }
    $env:B2_BROWSER = '1'
    go test -count=1 -v -tags=integration -run '^(TestTicketStatsHTTP|TestDatabaseAndMigrations)$' ./tests/integration
    if ($Benchmark) {
        foreach ($size in 1000,10000,100000) {
            $env:B2_ROWS = "$size"
            go test -count=1 -v -timeout 12m -tags='integration,b2bench' -run '^TestB2Benchmark$' ./tests/integration
        }
    }
} finally {
    if ($created) { docker stop $name | Out-Null }
}
