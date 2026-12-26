# Run in a fresh PowerShell 7 process from the repository root.
# This disposable project owns its network, volume, generated identities and mock provider.
param([string]$ProxySubnet='172.30.74.0/28',[string]$WebIP='172.30.74.2',[string]$ApiIP='172.30.74.3',[switch]$B3)
$ErrorActionPreference='Stop'
Set-Location (Split-Path -Parent $PSScriptRoot)
$project='supportflow-b1-'+[guid]::NewGuid().ToString('N')
function Secret { [guid]::NewGuid().ToString('N')+[guid]::NewGuid().ToString('N') }
function Compose {
    $result=docker compose --env-file $emptyEnv -p $project --profile tools --profile demo @args
    if ($LASTEXITCODE -ne 0) {throw 'B1 Compose command failed'}
    $result
}
function Port($service,$internal) {
    [int]((Compose port $service $internal) -split ':')[-1]
}
function Assert-Status($method,$url,$data,$token,$expected) {
    $options=@{Method=$method;Uri=$url;SkipHttpErrorCheck=$true;TimeoutSec=8}
    if($data){$options.Body=($data | ConvertTo-Json -Compress);$options.ContentType='application/json'}
    if($token){$options.Headers=@{Authorization="Bearer $token"}}
    $res=Invoke-WebRequest @options
    if([int]$res.StatusCode -ne $expected){throw "$method returned $($res.StatusCode), expected $expected"}
    $res.Content | ConvertFrom-Json
}
$work=New-Item -ItemType Directory -Force (Join-Path '.cache' $project)
$emptyEnv=Join-Path $work.FullName 'empty.env'
New-Item -ItemType File $emptyEnv | Out-Null
$env:DB_NAME='supportflow_b1'
$env:DB_USER='supportflow'
$env:DB_PASSWORD=Secret
$env:MYSQL_ROOT_PASSWORD=Secret
$env:JWT_SECRET=Secret
$env:REDIS_PASSWORD=Secret
$env:STAFF_PASSWORD=Secret
$env:AI_API_KEY=Secret
$env:AI_BASE_URL='http://127.0.0.1:19090/v1'
$env:AI_MODEL='local-demo'
$env:WEB_PROXY_SUBNET=$ProxySubnet
$env:WEB_PROXY_IP=$WebIP
$env:API_PROXY_IP=$ApiIP
$env:E2E_LOCAL_MOCK='1'
$env:LOGIN_LIMIT_NAMESPACE='acceptance'
$env:LOGIN_IP_LIMIT='30'
$env:LOGIN_ACCOUNT_LIMIT='5'
$env:LOGIN_LIMIT_WINDOW='60s'
$env:E2E_ACCOUNT_LIMIT='5'
$env:TEST_DATABASE_NAME='supportflow_b1_test'
$env:WEB_PORT=$env:DB_PORT=$env:PORT=$env:REDIS_PORT='0'
if ($B3) { $env:SHUTDOWN_TIMEOUT='9s'; $env:AI_TIMEOUT='20s' }
$started=$false
try {
    # Compare the container's schema with the checkout, not with the image's own files.
    $versions = Get-ChildItem -LiteralPath ./migrations -File -Filter '*.up.sql' | ForEach-Object {
        if ($_.Name -cnotmatch '^([0-9]+)_.+\.up\.sql$') { throw "Invalid migration name: $($_.Name)" }
        [uint64]$Matches[1]
    }
    $latest = $versions | Sort-Object -Descending | Select-Object -First 1
    if (!$latest) { throw 'No numbered up migrations found' }
    Compose config --quiet
    Compose build api tools web mock-ai
    $started=$true
    Compose up -d --wait mysql
    Compose run --rm tools up
    Compose run --rm tools version
    $version=Compose exec -T mysql sh -ec 'MYSQL_PWD="$MYSQL_PASSWORD" mysql -N -B -u"$MYSQL_USER" "$MYSQL_DATABASE" -e "SELECT version, dirty+0 FROM schema_migrations"'
    if (($version -join ' ') -notmatch "^${latest}\s+0$") { throw "Expected migration version $latest with dirty=false" }
    $env:E2E_ADMIN_EMAIL='admin@example.test'
    $env:E2E_ADMIN_PASSWORD=$env:STAFF_PASSWORD
    Compose run --rm -e STAFF_PASSWORD --entrypoint /app/admin tools -role admin -email $env:E2E_ADMIN_EMAIL -display-name 'B1 Admin'
    Compose up -d --wait api mock-ai web
    $api="http://127.0.0.1:$(Port api 8080)"
    $env:E2E_URL="http://127.0.0.1:$(Port web 80)"
    $env:E2E_LOCAL_MOCK='1'
    $credentials=@{email='user@example.test';password=(Secret)}
    Assert-Status POST "$api/api/v1/auth/login" $credentials $null 503 | Out-Null
    Compose up -d --wait redis
    Assert-Status POST "$api/api/v1/auth/register" ($credentials+@{display_name='B1 User'}) $null 201 | Out-Null
    function Login {
        return (Assert-Status POST "$api/api/v1/auth/login" $credentials $null 200).access_token
    }
    $token=Login
    if ($B3) {
        . (Join-Path $PSScriptRoot 'test-b3-shutdown.ps1')
        Test-ContainerShutdown
        return
    }
    $apiID=Compose ps -q api
    $apiStarted=docker inspect --format '{{.State.StartedAt}}' $apiID
    $redisID=Compose ps -q redis
    Compose stop redis
    Push-Location web
    try {
        $env:E2E_LOGIN_OUTAGE='1'
        node --test tests/login-limit.test.js
        if ($LASTEXITCODE -ne 0){throw 'Browser login outage check failed'}
    } finally {
        Remove-Item Env:E2E_LOGIN_OUTAGE -ErrorAction SilentlyContinue
        Pop-Location
    }
    Assert-Status POST "$api/api/v1/auth/login" $credentials $null 503 | Out-Null
    Assert-Status GET "$api/healthz" $null $null 200 | Out-Null
    Assert-Status GET "$api/readyz" $null $null 200 | Out-Null
    $ticket=Assert-Status POST "$api/api/v1/tickets" @{title='B1';description='Redis outage'} $token 201
    Assert-Status GET "$api/api/v1/tickets/$($ticket.id)" $null $token 200 | Out-Null
    Compose up -d --wait redis
    if ((Compose ps -q redis) -ne $redisID){throw 'Redis was replaced during restart test'}
    if (!(Login) -or (docker inspect --format '{{.State.StartedAt}}' $apiID) -ne $apiStarted){throw 'API recovery failed'}

    # Generate a request inside the web container. Only Nginx sees the loopback peer.
    Compose exec -T web sh -c 'wget -O /dev/null --header="X-Forwarded-For: 203.0.113.99" --post-data="{}" http://127.0.0.1/api/v1/auth/login 2>&1 | grep -q "400"'
    $digest=[Convert]::ToHexString([Security.Cryptography.SHA256]::HashData([Text.Encoding]::ASCII.GetBytes('127.0.0.1'))).ToLowerInvariant()
    $count=Compose exec -T redis sh -c 'REDISCLI_AUTH="$REDIS_PASSWORD" redis-cli --raw GET "$1"' sh "supportflow:login:acceptance:ip:$digest"
    if ([int]$count -lt 1){throw 'Nginx peer not accounted for'}
    $fake=[Convert]::ToHexString([Security.Cryptography.SHA256]::HashData([Text.Encoding]::ASCII.GetBytes('203.0.113.99'))).ToLowerInvariant()
    $fakeCount=Compose exec -T redis sh -c 'REDISCLI_AUTH="$REDIS_PASSWORD" redis-cli --raw GET "$1"' sh "supportflow:login:acceptance:ip:$fake"
    if ($fakeCount){throw 'Client-supplied forwarding header reached the counter'}

    Push-Location web
    try {
        $npm = if ($IsWindows) { 'npm.cmd' } else { 'npm' }
        & $npm run test:e2e
        if ($LASTEXITCODE -ne 0) { throw 'Browser regression failed' }
    } finally { Pop-Location }
    Compose exec -T mysql sh -ec 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot -e "CREATE DATABASE supportflow_b1_test CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci; GRANT ALL ON supportflow_b1_test.* TO supportflow;"'
    # Pass host settings only to the Go tests, then restore Compose's dynamic port settings.
    $env:DB_PORT=Port mysql 3306
    $env:REDIS_PORT=Port redis 6379
    $env:REDIS_HOST=$env:DB_HOST='127.0.0.1'
    try {
        go test -tags=integration -count=1 ./tests/integration ./internal/ratelimit
        if($LASTEXITCODE -ne 0){throw 'Live integration regression failed'}
    } finally {$env:DB_PORT=$env:REDIS_PORT='0'}
} finally {
    if($started){Compose down -v}
}
