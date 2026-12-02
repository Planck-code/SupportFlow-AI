# Invoked only inside test-b1.ps1's disposable Compose project.
function Test-ContainerShutdown {
    # Exercise the proxy's own 413 path with unique synthetic values in
    # the URL, credentials and body, then inspect the actual container logs.
    $marker=[guid]::NewGuid().ToString('N')
    $oversize=Invoke-WebRequest -Method POST -Uri "$env:E2E_URL/api/v1/$marker?q=$marker" -Headers @{Authorization="Bearer $marker";Cookie="fixture=$marker"} -Body ($marker + ('x'*131072)) -ContentType 'application/json' -SkipHttpErrorCheck -TimeoutSec 5
    if ([int]$oversize.StatusCode -ne 413 -or ($oversize.Content | ConvertFrom-Json).code -ne 'body_too_large'){throw 'Expected bounded JSON response from proxy'}
    if (((docker logs (Compose ps -q web) 2>&1) -join ' ').Contains($marker)){throw 'Sensitive value in Nginx logs'}
    $agentEmail='shutdown-agent@example.test'
    Compose run --rm -e STAFF_PASSWORD --entrypoint /app/admin tools -role agent -email $agentEmail -display-name 'Shutdown Agent'
    $http=[Net.Http.HttpClient]::new()
    try {
        foreach ($mode in 'forced','normal') {
            $api="http://127.0.0.1:$(Port api 8080)"
            $agent=(Assert-Status POST "$api/api/v1/auth/login" @{email=$agentEmail;password=$env:STAFF_PASSWORD} $null 200).access_token
            $ticket=Assert-Status POST "$api/api/v1/tickets" @{title='shutdown';description='synthetic shutdown fixture'} $token 201
            $url="$api/api/v1/tickets/$($ticket.id)"
            Assert-Status POST "$url/claim" @{} $agent 200 | Out-Null
            $mock=Compose ps -q mock-ai
            $container=Compose ps -q api
            function RunState {
                $sql="SELECT CONCAT(status,'/',COALESCE(error_category,'ok')) FROM ai_runs WHERE ticket_id=$([uint64]$ticket.id)"
                Compose exec -T mysql sh -ec 'MYSQL_PWD="$MYSQL_PASSWORD" mysql -N -u"$MYSQL_USER" "$MYSQL_DATABASE" -e "$1"' sh $sql
            }
            Compose pause mock-ai
            try {
                $http.DefaultRequestHeaders.Authorization=[Net.Http.Headers.AuthenticationHeaderValue]::new('Bearer',$agent)
                $post=$http.PostAsync("$url/ai-runs",[Net.Http.StringContent]::new('{}'))
                $watch=[Diagnostics.Stopwatch]::StartNew()
                while ((RunState) -ne 'running/ok') {
                    if ($watch.Elapsed.TotalSeconds -gt 4){throw 'Model request never reached running'}
                    Start-Sleep -Milliseconds 80
                }
                if ($mode -eq 'normal'){Start-Sleep -Seconds 11}
                $start=[Diagnostics.ProcessStartInfo]::new('docker')
                $start.UseShellExecute=$false
                $start.CreateNoWindow=$true
                $start.ArgumentList.Add('stop')
                $start.ArgumentList.Add($container)
                $watch.Restart()
                $stop=[Diagnostics.Process]::Start($start)
                # Wait until the API has actually received SIGTERM and closed its listener.
                do {
                    try {$alive=(Invoke-WebRequest "$api/healthz" -TimeoutSec 1).StatusCode -eq 200}
                    catch {$alive=$false}
                    if ($watch.Elapsed.TotalSeconds -gt 3){throw 'Listener remained available during drain'}
                    if ($alive){Start-Sleep -Milliseconds 50}
                } while ($alive)
                if ($mode -eq 'normal'){Compose unpause mock-ai}
                if (!$stop.WaitForExit(10000) -or $stop.ExitCode -ne 0){throw 'docker stop failed'}
                if ((docker inspect --format '{{.State.ExitCode}}' $container) -ne '0' -or $watch.Elapsed.TotalSeconds -gt 10){throw 'Unexpected exit status or duration'}
                $logs=(docker logs $container 2>&1 | Out-String)
                if (!$logs.Contains('shutdown complete') -or !$logs.Contains('stop signal received')){throw 'Missing lifecycle log'}
                foreach ($secret in @($agent,$token,$env:STAFF_PASSWORD,$env:REDIS_PASSWORD,$env:DB_PASSWORD,$env:AI_API_KEY,'synthetic shutdown fixture')){
                    if ($logs.Contains($secret)){throw 'Sensitive value in API logs'}
                }
                if ($mode -eq 'forced'){
                    if ((RunState) -ne 'failed/canceled' -or !$logs.Contains('shutdown grace expired')){throw 'Canceled run was not finalized'}
                } else {
                    if ((RunState) -ne 'succeeded/ok' -or [int]$post.GetAwaiter().GetResult().StatusCode -ne 201){throw 'In-flight model request failed'}
                }
                Write-Host "B3 SIGTERM $mode passed in $($watch.ElapsedMilliseconds) ms"
            } finally {
                if ((docker inspect --format '{{.State.Paused}}' $mock) -eq 'true'){Compose unpause mock-ai}
            }
            if ($mode -eq 'forced'){
                Compose rm -sf mock-ai
                Compose up -d --wait api mock-ai
            }
        }
    } finally {$http.Dispose()}
}
