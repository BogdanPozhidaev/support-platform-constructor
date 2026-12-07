param([ValidateSet('setup','api','worker','scanner','stop')][string]$Action='setup')
$ErrorActionPreference='Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)
$secretPath=Join-Path (Get-Location) '.local/dev-secrets.xml'
function New-Value { $b=New-Object byte[] 32; $rng=[Security.Cryptography.RandomNumberGenerator]::Create();try{$rng.GetBytes($b)}finally{$rng.Dispose()};[Convert]::ToBase64String($b) }
if (!(Test-Path -LiteralPath $secretPath)) {
    if ($Action -ne 'setup') {throw 'Run setup first'}
    [IO.Directory]::CreateDirectory((Split-Path $secretPath)) | Out-Null
    $vault=@{}
    foreach ($name in 'ADMIN','API','WORKER','SCANNER','OBJECT_ADMIN','OBJECT_APP','KEY') {
        $vault[$name]=ConvertTo-SecureString (New-Value) -AsPlainText -Force
    }
    $vault | Export-Clixml -LiteralPath $secretPath
}
$vault=Import-Clixml -LiteralPath $secretPath
if ($Action -eq 'setup' -and !$vault.ContainsKey('SCANNER')) {
    $vault['SCANNER']=ConvertTo-SecureString (New-Value) -AsPlainText -Force
    $vault | Export-Clixml -LiteralPath $secretPath
}
function Value($name) { [Net.NetworkCredential]::new('', $vault[$name]).Password }
$env:DEV_DB_ADMIN=Value ADMIN
$env:DEV_OBJECT_ADMIN=Value OBJECT_ADMIN
$env:DEV_OBJECT_APP=Value OBJECT_APP
$compose=@('compose','-f','deploy/compose.yaml')
if ($Action -eq 'stop') { & docker @compose --profile scanner stop; exit $LASTEXITCODE }
if ($Action -eq 'setup') {
    & docker @compose up -d --wait db mail objects
    if ($LASTEXITCODE) {throw 'Dependencies failed'}
    $env:MIGRATION_DATABASE_URL='postgres://postgres:'+ [uri]::EscapeDataString((Value ADMIN)) +'@127.0.0.1:55439/postgres?sslmode=disable'
    go run ./cmd/migrate
    if ($LASTEXITCODE) {throw 'Migration failed'}
    foreach ($kind in 'API','WORKER','SCANNER') {
        $login='support_dev_'+$kind.ToLowerInvariant()
        $role='support_'+$kind.ToLowerInvariant()
        $exists=& docker @compose exec -T db psql -qAt -U postgres -c "select 1 from pg_roles where rolname='$login'"
        if($LASTEXITCODE) {throw 'Role check failed'}
        if($exists -ne '1') {
            $pass=Value $kind
            "create role $login login password '$pass';" | & docker @compose exec -T db psql -q -v ON_ERROR_STOP=1 -U postgres
            if ($LASTEXITCODE) {throw 'Runtime role failed'}
        }
        "GRANT $role TO $login;" | & docker @compose exec -T db psql -q -v ON_ERROR_STOP=1 -U postgres
        if ($LASTEXITCODE) {throw 'Runtime role grant failed'}
    }
    Write-Output 'Ready. Start api and worker in separate terminals. Mail UI at http://127.0.0.1:58025'
    exit 0
}
if ($Action -eq 'scanner') {
    & docker @compose --profile scanner up -d clamd
    if ($LASTEXITCODE) {throw 'ClamAV failed'}
}
$kind=$Action.ToUpperInvariant()
$env:DATABASE_URL='postgres://support_dev_'+$kind.ToLowerInvariant()+':'+[uri]::EscapeDataString((Value $kind))+'@127.0.0.1:55439/postgres?sslmode=disable'
$env:APP_ENV='local'
if ($Action -ne 'scanner') {$env:DATA_KEY=Value KEY}
else {Remove-Item Env:DATA_KEY -ErrorAction SilentlyContinue}
$env:SMTP_ADDR='127.0.0.1:51025'
$env:SMTP_FROM='support@example.invalid'
$env:S3_ENDPOINT='127.0.0.1:59000'
$env:S3_ACCESS_KEY='app-storage'
$env:S3_SECRET_KEY=Value OBJECT_APP
$env:S3_BUCKET='support-private'
$env:S3_TLS='false'
$env:CLAMD_ADDR='127.0.0.1:53310'
Remove-Item Env:DEV_DB_ADMIN,Env:DEV_OBJECT_ADMIN,Env:DEV_OBJECT_APP -ErrorAction SilentlyContinue
go run "./cmd/$Action"
exit $LASTEXITCODE
