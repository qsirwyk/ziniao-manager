$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot
$go = ".\.tools\go\bin\go.exe"
if (!(Test-Path $go)) { $go = "go.exe" }
if (!(Test-Path frontend/node_modules)) {
    npm.cmd --prefix frontend ci
    if ($LASTEXITCODE) { throw "npm ci failed" }
}
npm.cmd --prefix frontend run build
if ($LASTEXITCODE) { throw "frontend failed" }
& $go test -buildvcs=false -tags "desktop,production" .
if ($LASTEXITCODE) { throw "tests failed" }
& $go build -buildvcs=false -tags "desktop,production" -ldflags "-H windowsgui -s -w" -o ZiniaoManager.exe .
if ($LASTEXITCODE) { throw "build failed" }
