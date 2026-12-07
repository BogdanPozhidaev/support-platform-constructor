param([string]$PostgresBin='C:\Program Files\PostgreSQL\18\bin')
$ErrorActionPreference='Stop'
$frontend=Split-Path $PSScriptRoot -Parent
$repository=Split-Path $frontend -Parent
Set-Location $repository
function New-Secret {
    $b=New-Object byte[] 32
    $rng=[Security.Cryptography.RandomNumberGenerator]::Create()
    try{$rng.GetBytes($b)}finally{$rng.Dispose()}
    [Convert]::ToBase64String($b)
}
function Free-Port {
    $listener=[Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback,0)
    $listener.Start()
    try{$listener.LocalEndpoint.Port}finally{$listener.Stop()}
}
$base=[IO.Path]::GetFullPath((Join-Path $repository '.local'))
[IO.Directory]::CreateDirectory($base) | Out-Null
$root=Join-Path $base ('web-test-'+[guid]::NewGuid().ToString('N'))
[IO.Directory]::CreateDirectory($root) | Out-Null
$data=Join-Path $root 'data'
$pf=Join-Path $root 'password'
$admin=New-Secret
$app=New-Secret
$workerPassword=New-Secret
$port=Free-Port
$db=$null
$api=$null
$worker=$null
try {
    [IO.File]::WriteAllText($pf,$admin,[Text.UTF8Encoding]::new($false))
    & (Join-Path $PostgresBin initdb.exe) -D $data -U postgres -A scram-sha-256 --pwfile=$pf --encoding=UTF8 --locale=C | Out-Null
    if($LASTEXITCODE){throw 'initdb failed'}
    Remove-Item -LiteralPath $pf
    $db=Start-Process -FilePath (Join-Path $PostgresBin postgres.exe) -ArgumentList @('-D',('"' + $data + '"'),'-h','127.0.0.1','-p',"$port") -PassThru -WindowStyle Hidden -RedirectStandardOutput (Join-Path $root 'postgres.out') -RedirectStandardError (Join-Path $root 'postgres.log')
    $ready=$false
    for($i=0;$i -lt 40;$i++){
        if($db.HasExited){break}
        & (Join-Path $PostgresBin pg_isready.exe) -h 127.0.0.1 -p $port *> $null
        if(!$LASTEXITCODE){$ready=$true;break}
        Start-Sleep -Milliseconds 250
    }
    if(!$ready){throw 'isolated PostgreSQL failed'}
    $env:MIGRATION_DATABASE_URL='postgres://postgres:'+ [uri]::EscapeDataString($admin) +"@127.0.0.1:${port}/postgres?sslmode=disable"
    go run ./cmd/migrate
    if($LASTEXITCODE){throw 'migration failed'}
    $env:PGPASSWORD=$admin
    @(
        "CREATE ROLE web_runtime LOGIN PASSWORD '$app' IN ROLE support_api;"
        "CREATE ROLE web_worker LOGIN PASSWORD '$workerPassword' IN ROLE support_worker;"
    ) | & (Join-Path $PostgresBin psql.exe) -h 127.0.0.1 -p $port -U postgres -q -v ON_ERROR_STOP=1
    if($LASTEXITCODE){throw 'runtime role setup failed'}
    Remove-Item Env:PGPASSWORD,Env:MIGRATION_DATABASE_URL
    $exe=Join-Path $root 'api.exe'
    go build -o $exe ./cmd/api
    if($LASTEXITCODE){throw 'API build failed'}
    $workerExe=Join-Path $root 'worker.exe'
    go build -o $workerExe ./cmd/worker
    if($LASTEXITCODE){throw 'Worker build failed'}
    $env:DATABASE_URL='postgres://web_runtime:'+ [uri]::EscapeDataString($app) +"@127.0.0.1:${port}/postgres?sslmode=disable"
    $env:APP_ENV='local'
    $env:TRUST_LOOPBACK_CLIENT_IP='false'
    $env:DATA_KEY=New-Secret
    $env:LIVE_SMTP_PORT=Free-Port
    $env:SMTP_ADDR='127.0.0.1:'+$env:LIVE_SMTP_PORT
    $env:SMTP_FROM='test@example.invalid'
    $env:WEBHOOK_DESTINATIONS='https://events.example.invalid/receive'
    $apiPort=Free-Port
    $env:LISTEN_ADDR="127.0.0.1:$apiPort"
    $api=Start-Process -FilePath $exe -PassThru -WindowStyle Hidden -RedirectStandardOutput (Join-Path $root 'api.out') -RedirectStandardError (Join-Path $root 'api.log')
    $ready=$false
    for($i=0;$i -lt 40;$i++){
        try{$ready=(Invoke-RestMethod "http://127.0.0.1:$apiPort/health/ready" -TimeoutSec 2).ready;if($ready){break}}
        catch{if($api.HasExited){break};Start-Sleep -Milliseconds 250}
    }
    if(!$ready){throw 'API readiness failed'}
    $env:DATABASE_URL='postgres://web_worker:'+ [uri]::EscapeDataString($workerPassword) +"@127.0.0.1:${port}/postgres?sslmode=disable"
    $worker=Start-Process -FilePath $workerExe -PassThru -WindowStyle Hidden -RedirectStandardOutput (Join-Path $root 'worker.out') -RedirectStandardError (Join-Path $root 'worker.log')
    $env:BACKEND_PROXY_TARGET="http://127.0.0.1:$apiPort"
    $env:SUPPORT_WEB_LIVE='1'
    Set-Location $frontend
    npm run test:e2e -- e2e/live.spec.ts
    if($LASTEXITCODE){throw 'live browser test failed'}
} finally {
    if($worker -and !$worker.HasExited){$worker.Kill();$worker.WaitForExit()}
    if($api -and !$api.HasExited){$api.Kill();$api.WaitForExit()}
    if($db -and !$db.HasExited){
        & (Join-Path $PostgresBin pg_ctl.exe) -D $data -m fast -w -t 10 stop | Out-Null
        if(!$db.WaitForExit(10000)){throw "PostgreSQL test instance failed to stop at $root"}
    }
    $checked=(Resolve-Path -LiteralPath $root).Path
    if(([IO.Path]::GetDirectoryName($checked) -eq $base) -and ([IO.Path]::GetFileName($checked) -match '^web-test-[0-9a-f]{32}$')){Remove-Item -Recurse -Force -LiteralPath $checked}
}
