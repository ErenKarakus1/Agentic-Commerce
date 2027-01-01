$ErrorActionPreference = 'Stop'

$repoRoot = Split-Path -Parent $PSScriptRoot
$previousGoCache = $env:GOCACHE
$env:GOCACHE = Join-Path $env:TEMP 'agentic-commerce-go-test-cache'
try {
    $modules = @(
        'apps/ecommerce',
        'apps/payment-provider',
        'apps/agent',
        'tests/e2e'
    )

    foreach ($module in $modules) {
        Push-Location (Join-Path $repoRoot $module)
        try {
            Write-Host "Testing $module"
            go test ./...
            if ($LASTEXITCODE -ne 0) {
                throw "Tests failed in $module"
            }
        }
        finally {
            Pop-Location
        }
    }
}
finally {
    if ($null -eq $previousGoCache) {
        Remove-Item Env:GOCACHE -ErrorAction SilentlyContinue
    }
    else {
        $env:GOCACHE = $previousGoCache
    }
}
