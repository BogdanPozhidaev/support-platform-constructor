$ErrorActionPreference = 'Stop'
$container = 'support-integration-' + [guid]::NewGuid().ToString('N')
function RandomPassword {
    $bytes = New-Object byte[] 32
    $rng = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $rng.GetBytes($bytes) } finally { $rng.Dispose() }
    [Convert]::ToBase64String($bytes).Replace('+','x').Replace('/','y').TrimEnd('=')
}
$superPassword = RandomPassword
$appPassword = RandomPassword
$workerPassword = RandomPassword
$scannerPassword = RandomPassword
$env:POSTGRES_PASSWORD = $superPassword
try {
    docker run --detach --rm --name $container --env POSTGRES_PASSWORD -p '127.0.0.1::5432' postgres:17-alpine | Out-Null
    if ($LASTEXITCODE) { throw 'PostgreSQL container failed to start' }
    for ($i=0; $i -lt 60; $i++) {
        docker exec $container pg_isready -U postgres *> $null
        if (!$LASTEXITCODE) { break }
        Start-Sleep -Milliseconds 500
    }
    $port = (docker port $container 5432/tcp).Trim().Split(':')[-1]
    $env:MIGRATION_DATABASE_URL = "postgres://postgres:${superPassword}@127.0.0.1:${port}/postgres?sslmode=disable"
    go run ./cmd/migrate
    if ($LASTEXITCODE) { throw 'Migration failed' }
    go run ./cmd/migrate
    if ($LASTEXITCODE) { throw 'Migration replay failed' }
    @(
        "CREATE ROLE integration_runtime LOGIN PASSWORD '$appPassword' IN ROLE support_api;"
        "CREATE ROLE integration_worker LOGIN PASSWORD '$workerPassword' IN ROLE support_worker;"
        "CREATE ROLE integration_scanner LOGIN PASSWORD '$scannerPassword' IN ROLE support_scanner;"
    ) | docker exec -i $container psql -v ON_ERROR_STOP=1 -U postgres -q
    if ($LASTEXITCODE) { throw 'Runtime role failed' }
    $env:SUPPORT_TEST_DSN = "postgres://integration_runtime:${appPassword}@127.0.0.1:${port}/postgres?sslmode=disable"
    $env:SUPPORT_TEST_WORKER_DSN = "postgres://integration_worker:${workerPassword}@127.0.0.1:${port}/postgres?sslmode=disable"
    $env:SUPPORT_TEST_SCANNER_DSN = "postgres://integration_scanner:${scannerPassword}@127.0.0.1:${port}/postgres?sslmode=disable"
    go test -count=1 -v ./...
    if ($LASTEXITCODE) { throw 'Integration tests failed' }
} finally {
    docker stop $container | Out-Null
    Remove-Item Env:POSTGRES_PASSWORD,Env:MIGRATION_DATABASE_URL,Env:SUPPORT_TEST_DSN,Env:SUPPORT_TEST_WORKER_DSN,Env:SUPPORT_TEST_SCANNER_DSN -ErrorAction SilentlyContinue
}
