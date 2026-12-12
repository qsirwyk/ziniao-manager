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
$out = Join-Path $PSScriptRoot 'release\ZiniaoManager'
New-Item -ItemType Directory -Force -Path $out | Out-Null
$target = Join-Path $out 'ZiniaoManager.exe'
$stage = Join-Path $out 'ZiniaoManager.build'
& $go build -buildvcs=false -tags "desktop,production" -ldflags "-H windowsgui -s -w" -o $stage .
if ($LASTEXITCODE) { throw "build failed" }
$running = Get-Process -Name ZiniaoManager -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq $target }
foreach ($app in $running) {
    Stop-Process -InputObject $app -Force
    if (!$app.WaitForExit(5000)) { throw "Manager still running" }
}
Move-Item -LiteralPath $stage -Destination $target -Force
if ($running) { Start-Process -FilePath $target -WindowStyle Normal }
