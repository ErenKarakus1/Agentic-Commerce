$ErrorActionPreference = 'Stop'

$repoRoot = Split-Path -Parent $PSScriptRoot
$previousRunE2E = $env:RUN_E2E
$previousGoCache = $env:GOCACHE
$env:GOCACHE = Join-Path $env:TEMP 'agentic-commerce-go-test-cache'
Push-Location (Join-Path $repoRoot 'tests/e2e')
try {
    $env:RUN_E2E = '1'
    go test -v -count=1 ./...
    if ($LASTEXITCODE -ne 0) {
        throw 'End-to-end tests failed'
    }
}
finally {
    if ($null -eq $previousRunE2E) {
        Remove-Item Env:RUN_E2E -ErrorAction SilentlyContinue
    }
    else {
        $env:RUN_E2E = $previousRunE2E
    }
    if ($null -eq $previousGoCache) {
        Remove-Item Env:GOCACHE -ErrorAction SilentlyContinue
    }
    else {
        $env:GOCACHE = $previousGoCache
    }
    Pop-Location
}
