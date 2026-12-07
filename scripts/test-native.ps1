param([string]$PostgresBin='C:\Program Files\PostgreSQL\18\bin', [switch]$UpgradeFrom8, [switch]$RestoreDrill)
$ErrorActionPreference='Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)
function New-TestSecret { $b=New-Object byte[] 32; $rng=[Security.Cryptography.RandomNumberGenerator]::Create();try{$rng.GetBytes($b)}finally{$rng.Dispose()};[Convert]::ToBase64String($b) }
function AvailablePort { $listener=[Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback,0);$listener.Start();try{$listener.LocalEndpoint.Port}finally{$listener.Stop()} }
$base=[IO.Path]::GetFullPath((Join-Path (Get-Location) '.local'))
[IO.Directory]::CreateDirectory($base) | Out-Null
$root=Join-Path $base ('pg-test-'+[guid]::NewGuid().ToString('N'))
[IO.Directory]::CreateDirectory($root) | Out-Null
$data=Join-Path $root 'data'
$pf=Join-Path $root 'pw'
$admin=New-TestSecret
$app=New-TestSecret
$workerPassword=New-TestSecret
$scannerPassword=New-TestSecret
$port=AvailablePort
$database=$null
$process=$null
try {
    [IO.File]::WriteAllText($pf,$admin,[Text.UTF8Encoding]::new($false))
    & (Join-Path $PostgresBin initdb.exe) -D $data -U postgres -A scram-sha-256 --pwfile=$pf --encoding=UTF8 --locale=C | Out-Null
    if($LASTEXITCODE){throw 'initdb failed'}
    Remove-Item -LiteralPath $pf
    $argsDb=@('-D',('"' + $data + '"'),'-h','127.0.0.1','-p',"$port")
    $database=Start-Process -FilePath (Join-Path $PostgresBin postgres.exe) -ArgumentList $argsDb -PassThru -WindowStyle Hidden -RedirectStandardOutput (Join-Path $root 'postgres.out') -RedirectStandardError (Join-Path $root 'postgres.log')
    $databaseReady=$false
    for ($i=0;$i -lt 30;$i++) {
        if($database.HasExited){break}
        & (Join-Path $PostgresBin pg_isready.exe) -h 127.0.0.1 -p $port *> $null
        if(!$LASTEXITCODE){$databaseReady=$true;break}
        Start-Sleep -Milliseconds 250
    }
    if(!$databaseReady){throw 'isolated PostgreSQL failed'}
    $env:MIGRATION_DATABASE_URL='postgres://postgres:'+ [uri]::EscapeDataString($admin) +"@127.0.0.1:${port}/postgres?sslmode=disable"
    $env:PGPASSWORD=$admin
    $psql=Join-Path $PostgresBin psql.exe
    $psqlArgs=@('-h','127.0.0.1','-p',"$port",'-U','postgres','-q','-v','ON_ERROR_STOP=1')
    if($UpgradeFrom8){
        foreach($file in Get-ChildItem migrations/00[1-8]_*.sql | Sort-Object Name){
            & $psql @psqlArgs -f $file.FullName
            if($LASTEXITCODE){throw 'legacy test schema migration failed'}
        }
        @'
BEGIN;
SET search_path=support,pg_catalog;
INSERT INTO accounts(id,email,password_hash,enabled)
 VALUES('00000000-0000-4000-8000-000000000001','upgrade@example.invalid','unused',false);
INSERT INTO projects(id,owner,name)
 VALUES('00000000-0000-4000-8000-000000000002','00000000-0000-4000-8000-000000000001','Upgrade fixture');
INSERT INTO memberships(project_id,account,role)
 VALUES('00000000-0000-4000-8000-000000000002','00000000-0000-4000-8000-000000000001','moderator');
INSERT INTO configs VALUES('00000000-0000-4000-8000-000000000002',1,'anonymous',60,false);
INSERT INTO tickets(project_id,id,config_version,due_at,created_at)
 VALUES('00000000-0000-4000-8000-000000000002','00000000-0000-4000-8000-000000000003',1,'2026-01-01 01:00Z','2026-01-01 00:00Z');
INSERT INTO messages(project_id,ticket,seq,kind,body,created_at)
 VALUES('00000000-0000-4000-8000-000000000002','00000000-0000-4000-8000-000000000003',1,'note','Synthetic old note','2026-01-01 00:15Z');
COMMIT;
'@ | & $psql @psqlArgs
        if($LASTEXITCODE){throw 'legacy test fixture failed'}
    }
    go run ./cmd/migrate
    if($LASTEXITCODE){throw 'migration failed'}
    go run ./cmd/migrate
    if($LASTEXITCODE){throw 'migration replay failed'}
    if($UpgradeFrom8){
        $check=& $psql @psqlArgs -At -c "SELECT count(*) FROM support.tickets t JOIN support.ticket_state_history h ON (h.project_id,h.ticket)=(t.project_id,t.id) WHERE t.id='00000000-0000-4000-8000-000000000003' AND t.subject='' AND t.priority='normal' AND t.last_message_at='2026-01-01 00:15Z' AND t.updated_at=t.last_message_at AND h.state='created'"
        if($LASTEXITCODE -or $check -ne '1'){throw 'legacy test metadata or historical backfill failed'}
        Write-Output 'Populated schema 008 upgrade and historical backfill passed.'
    }
    @(
        "CREATE ROLE integration_runtime LOGIN PASSWORD '$app' IN ROLE support_api;"
        "CREATE ROLE integration_worker LOGIN PASSWORD '$workerPassword' IN ROLE support_worker;"
        "CREATE ROLE integration_scanner LOGIN PASSWORD '$scannerPassword' IN ROLE support_scanner;"
    ) | & $psql @psqlArgs
    if($LASTEXITCODE){throw 'role setup failed'}
    Remove-Item Env:PGPASSWORD,Env:MIGRATION_DATABASE_URL
    $env:SUPPORT_TEST_DSN='postgres://integration_runtime:'+ [uri]::EscapeDataString($app) +"@127.0.0.1:${port}/postgres?sslmode=disable"
    $env:SUPPORT_TEST_WORKER_DSN='postgres://integration_worker:'+ [uri]::EscapeDataString($workerPassword) +"@127.0.0.1:${port}/postgres?sslmode=disable"
    $env:SUPPORT_TEST_SCANNER_DSN='postgres://integration_scanner:'+ [uri]::EscapeDataString($scannerPassword) +"@127.0.0.1:${port}/postgres?sslmode=disable"
    go test -count=1 -v ./...
    if($LASTEXITCODE){throw 'tests failed'}
    if($RestoreDrill){
        $watch=[Diagnostics.Stopwatch]::StartNew()
        $backup=Join-Path $root 'pre-revocation.dump'
        $env:PGPASSWORD=$admin
        $restore='recovery_drill'
        $probe=New-TestSecret
        $probeHash=[Security.Cryptography.SHA256]::Create()
        try {$probeDigest=[BitConverter]::ToString($probeHash.ComputeHash([Text.Encoding]::UTF8.GetBytes($probe))).Replace('-','')}
        finally {$probeHash.Dispose()}
        $fixture=@'
BEGIN;
SET search_path=support,pg_catalog;
INSERT INTO accounts(id,email,password_hash,verified)
 VALUES('00000000-0000-4000-8000-000000000091','restore@example.invalid','unused',true);
INSERT INTO sessions(digest,account,scope,expires)
 VALUES(decode('__PROBE_DIGEST__','hex'),'00000000-0000-4000-8000-000000000091','active',now()+interval '1 hour');
INSERT INTO projects(id,owner,name)
 VALUES('00000000-0000-4000-8000-000000000092','00000000-0000-4000-8000-000000000091','Recovery fixture');
INSERT INTO memberships(project_id,account,role)
 VALUES('00000000-0000-4000-8000-000000000092','00000000-0000-4000-8000-000000000091','moderator');
INSERT INTO channels(project_id,id,bot_key,token,proof)
 VALUES('00000000-0000-4000-8000-000000000092','00000000-0000-4000-8000-000000000093','restore-fixture',decode('0002','hex'),decode('0003','hex'));
INSERT INTO audit(project_id,action) VALUES('00000000-0000-4000-8000-000000000092','recovery.fixture');
COMMIT;
'@
        $fixture.Replace('__PROBE_DIGEST__',$probeDigest) | & $psql @psqlArgs
        if($LASTEXITCODE){throw 'recovery fixture failed'}
        & (Join-Path $PostgresBin pg_dump.exe) -h 127.0.0.1 -p $port -U postgres -Fc -f $backup postgres
        if($LASTEXITCODE){throw 'pg_dump failed'}
        $digest=(Get-FileHash -LiteralPath $backup -Algorithm SHA256).Hash
        & $psql @psqlArgs -c "UPDATE support.accounts SET enabled=false WHERE id='00000000-0000-4000-8000-000000000091'; DELETE FROM support.sessions WHERE account='00000000-0000-4000-8000-000000000091';"
        if($LASTEXITCODE){throw 'source revocation failed'}
        & (Join-Path $PostgresBin createdb.exe) -h 127.0.0.1 -p $port -U postgres $restore
        if($LASTEXITCODE -or (Get-FileHash -LiteralPath $backup -Algorithm SHA256).Hash -ne $digest){throw 'recovery staging or digest check failed'}
        & (Join-Path $PostgresBin pg_restore.exe) -h 127.0.0.1 -p $port -U postgres --single-transaction --exit-on-error -d $restore $backup
        if($LASTEXITCODE){throw 'pg_restore failed'}
        $env:MIGRATION_DATABASE_URL='postgres://postgres:'+ [uri]::EscapeDataString($admin) +"@127.0.0.1:${port}/recovery_drill?sslmode=disable"
        go run ./cmd/migrate
        if($LASTEXITCODE){throw 'migrator could not use restored schema'}
        Remove-Item Env:MIGRATION_DATABASE_URL
        $before=& $psql @psqlArgs -d $restore -At -c "SELECT enabled AND EXISTS(SELECT 1 FROM support.sessions WHERE account=a.id) FROM support.accounts a WHERE id='00000000-0000-4000-8000-000000000091'"
        if($LASTEXITCODE -or $before -ne 't'){throw 'backup did not contain the pre-revocation fixture'}
        & $psql @psqlArgs -d $restore -v recovery_isolated=on -f deploy/recovery-fence.sql
        if($LASTEXITCODE){throw 'recovery fence failed'}
        $after=& $psql @psqlArgs -d $restore -At -c "SELECT NOT a.enabled AND NOT c.active AND NOT EXISTS(SELECT 1 FROM support.sessions WHERE account=a.id) AND (SELECT count(*) FROM support.audit WHERE project_id=c.project_id AND action IN ('recovery.fixture','recovery.fenced'))=2 FROM support.accounts a CROSS JOIN support.channels c WHERE a.id='00000000-0000-4000-8000-000000000091' AND c.id='00000000-0000-4000-8000-000000000093'"
        if($LASTEXITCODE -or $after -ne 't'){throw 'restored revocation or audit checks failed'}
        Remove-Item Env:PGPASSWORD
        $sourceDSNs=@($env:SUPPORT_TEST_DSN,$env:SUPPORT_TEST_WORKER_DSN,$env:SUPPORT_TEST_SCANNER_DSN)
        $env:SUPPORT_TEST_DSN=$sourceDSNs[0].Replace('/postgres?','/recovery_drill?')
        $env:SUPPORT_TEST_WORKER_DSN=$sourceDSNs[1].Replace('/postgres?','/recovery_drill?')
        $env:SUPPORT_TEST_SCANNER_DSN=$sourceDSNs[2].Replace('/postgres?','/recovery_drill?')
        $env:SUPPORT_TEST_REVOKED_PROBE=$probe
        go test -count=1 -v ./tests -run 'TestProcessPrivileges|TestTenantContextClearedAfterRollback|TestAcceptanceInvitationLifecycle'
        if($LASTEXITCODE){throw 'restored runtime checks failed'}
        Remove-Item Env:SUPPORT_TEST_REVOKED_PROBE
        $env:SUPPORT_TEST_DSN=$sourceDSNs[0]
        $env:SUPPORT_TEST_WORKER_DSN=$sourceDSNs[1]
        $env:SUPPORT_TEST_SCANNER_DSN=$sourceDSNs[2]
        Write-Output ("Synthetic PostgreSQL recovery drill passed in {0:N1}s." -f $watch.Elapsed.TotalSeconds)
    }
    $exe=Join-Path $root 'api.exe'
    go build -o $exe ./cmd/api
    if($LASTEXITCODE){throw 'API build failed'}
    $env:DATABASE_URL=$env:SUPPORT_TEST_DSN
    $env:APP_ENV='local'
    $env:TRUST_LOOPBACK_CLIENT_IP='false'
    $env:DATA_KEY=New-TestSecret
    $env:SMTP_ADDR='127.0.0.1:51025'
    $env:SMTP_FROM='test@example.invalid'
    $apiPort=AvailablePort
    $env:LISTEN_ADDR="127.0.0.1:$apiPort"
    $process=Start-Process -FilePath $exe -PassThru -WindowStyle Hidden
    $ready=$false
    for ($i=0;$i -lt 30;$i++) {try{$ready=(Invoke-RestMethod "http://127.0.0.1:$apiPort/health/ready" -TimeoutSec 2).ready;if($ready){break}}catch{Start-Sleep -Milliseconds 250}}
    if(!$ready){throw 'API readiness failed'}
    $spec=Invoke-RestMethod "http://127.0.0.1:$apiPort/openapi.json"
    if($spec.openapi -ne '3.1.0'){throw 'API contract unavailable'}
    Write-Output 'PostgreSQL integration, API readiness and served OpenAPI passed.'
} finally {
    if($process -and !$process.HasExited){$process.Kill();$process.WaitForExit()}
    if($database -and !$database.HasExited){
        & (Join-Path $PostgresBin pg_ctl.exe) -D $data -m fast -w -t 10 stop | Out-Null
        if(!$database.WaitForExit(10000)){throw "PostgreSQL test instance failed to stop at $root"}
    }
    $checked=(Resolve-Path -LiteralPath $root).Path
    if(([IO.Path]::GetDirectoryName($checked) -eq $base) -and ([IO.Path]::GetFileName($checked) -match '^pg-test-[0-9a-f]{32}$')){Remove-Item -Recurse -Force -LiteralPath $checked}
}
