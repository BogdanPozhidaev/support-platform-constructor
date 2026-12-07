param([string]$WslDistribution='Ubuntu',[switch]$RestoreDrill)
$ErrorActionPreference='Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)
$base=[IO.Path]::GetFullPath((Join-Path (Get-Location) '.local'))
[IO.Directory]::CreateDirectory($base) | Out-Null
$prefix='support-service-test-'+[guid]::NewGuid().ToString('N')
$root=Join-Path $base $prefix
[IO.Directory]::CreateDirectory($root) | Out-Null
$utf8=[Text.UTF8Encoding]::new($false)
$containers=@()
$previousWslEnv=$env:WSLENV
function Invoke-Docker([string[]]$Arguments) {
    $ErrorActionPreference='SilentlyContinue'
    & wsl -d $WslDistribution -- docker @Arguments 2>$null
    if($LASTEXITCODE){throw "Isolated Docker command failed: $($Arguments[0])"}
}
function Test-Port([int]$Port) {
    $tcp=[Net.Sockets.TcpClient]::new()
    try { $attempt=$tcp.ConnectAsync('127.0.0.1',$Port); $attempt.Wait(500) -and $tcp.Connected }
    catch { $false }
    finally { $tcp.Dispose() }
}
function Port($container,$service) {
    try { $binding=@(Invoke-Docker @('port',$container,"$service/tcp"))[0] }
    catch {
        $status=Invoke-Docker @('inspect','--format','{{.State.Status}} {{.State.ExitCode}}',$container)
        $ErrorActionPreference='SilentlyContinue'
        $details=& wsl -d $WslDistribution -- sh -c ("docker logs --tail 12 "+$container+" 2>&1") 2>$null
        $details | Where-Object {$_ -match 'error|configuration|failed|unknown|not found' -and $_ -notmatch 'password|secret|credential|token'} | ForEach-Object {Write-Host $_}
        throw "Docker service $service did not bind its port ($status)"
    }
    if($binding -notmatch '^127\.0\.0\.1:(\d+)$'){throw 'unexpected Docker port binding'}
    [int]$Matches[1]
}
try {
    $env:AWS_ACCESS_KEY_ID='app-storage'
    $env:AWS_SECRET_ACCESS_KEY=[guid]::NewGuid().ToString('N')
    $env:WEED_ADMIN_PASSWORD=[guid]::NewGuid().ToString('N')
    $env:WSLENV=(@($env:WSLENV,'AWS_ACCESS_KEY_ID/u','AWS_SECRET_ACCESS_KEY/u','WEED_ADMIN_PASSWORD/u') | Where-Object {$_}) -join ':'
    $store=$prefix+'-s3'
    $containers+=$store
    Invoke-Docker @('run','-d','--name',$store,'-p','127.0.0.1::8333','--tmpfs','/data:size=1073741824',
        '-e','AWS_ACCESS_KEY_ID','-e','AWS_SECRET_ACCESS_KEY','-e','WEED_ADMIN_PASSWORD','-e','S3_BUCKET=support-private',
        'chrislusf/seaweedfs:4.56','mini','-dir=/data','-ip.bind=0.0.0.0') | Out-Null
    $mail=$prefix+'-mail'
    $containers+=$mail
    Invoke-Docker @('run','-d','--name',$mail,'-p','127.0.0.1::1025','axllent/mailpit:v1.27.8') | Out-Null
    $marker=[Text.Encoding]::ASCII.GetBytes('support-platform-benign-scan-fixture')
    $signature=[BitConverter]::ToString($marker).Replace('-','').ToLowerInvariant()
    [IO.File]::WriteAllText((Join-Path $root 'qa.ndb'),"SupportPlatform.TestFixture:0:*:$signature`n",$utf8)
    $clamConfig=@('TCPSocket 3310','TCPAddr 0.0.0.0','DatabaseDirectory /var/lib/clamav','StreamMaxLength 5M')
    [IO.File]::WriteAllText((Join-Path $root 'clamd.conf'),($clamConfig -join "`n")+"`n",$utf8)
    $windowsPath=$root
    $wslPath=('/mnt/'+$windowsPath.Substring(0,1).ToLowerInvariant()+$windowsPath.Substring(2).Replace('\','/'))
    if($LASTEXITCODE -or !$wslPath.StartsWith('/mnt/')){throw 'could not map fixture path into WSL'}
    $scanner=$prefix+'-clamd'
    $containers+=$scanner
    Invoke-Docker @('create','--name',$scanner,'-p','127.0.0.1::3310',
        '--entrypoint','clamd','clamav/clamav:1.5.4','--foreground','--config-file=/etc/clamav/qa.conf') | Out-Null
    Invoke-Docker @('cp',"$wslPath/clamd.conf","${scanner}:/etc/clamav/qa.conf") | Out-Null
    Invoke-Docker @('cp',"$wslPath/qa.ndb","${scanner}:/var/lib/clamav/qa.ndb") | Out-Null
    Invoke-Docker @('start',$scanner) | Out-Null
    $s3Port=Port $store 8333
    $smtpPort=Port $mail 1025
    $clamPort=Port $scanner 3310
    $ready=$false
    for($i=0;$i -lt 90;$i++){
        if((Test-Port $s3Port) -and (Test-Port $smtpPort) -and (Test-Port $clamPort)){
            $ready=$true
            break
        }
        Start-Sleep -Milliseconds 500
    }
    if(!$ready){throw 'isolated network services did not become ready'}
    $env:SUPPORT_TEST_S3_ENDPOINT="127.0.0.1:$s3Port"
    $env:SUPPORT_TEST_S3_SECRET=$env:AWS_SECRET_ACCESS_KEY
    $env:SUPPORT_TEST_SMTP_ADDR="127.0.0.1:$smtpPort"
    $env:SUPPORT_TEST_CLAMD_ADDR="127.0.0.1:$clamPort"
    $testArgs=@('-NoProfile','-ExecutionPolicy','Bypass','-File','scripts/test-native.ps1','-UpgradeFrom8')
    if($RestoreDrill){$testArgs+='-RestoreDrill'}
    & powershell @testArgs
    if($LASTEXITCODE){throw 'real service suite failed'}
} finally {
    foreach($container in $containers){
        try { Invoke-Docker @('rm','-f','-v',$container) | Out-Null }
        catch { Write-Verbose "Could not remove temporary container $container" }
    }
    $env:WSLENV=$previousWslEnv
    Remove-Item Env:AWS_ACCESS_KEY_ID,Env:AWS_SECRET_ACCESS_KEY,Env:WEED_ADMIN_PASSWORD,
        Env:SUPPORT_TEST_S3_ENDPOINT,Env:SUPPORT_TEST_S3_SECRET,Env:SUPPORT_TEST_SMTP_ADDR,Env:SUPPORT_TEST_CLAMD_ADDR -ErrorAction SilentlyContinue
    $checked=(Resolve-Path -LiteralPath $root).Path
    if(([IO.Path]::GetDirectoryName($checked) -eq $base) -and ([IO.Path]::GetFileName($checked) -match '^support-service-test-[0-9a-f]{32}$')){
        Remove-Item -Recurse -Force -LiteralPath $checked
    }
}
