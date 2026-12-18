param([switch]$Check, [switch]$FullIM, [switch]$Browser, [switch]$Light)
$ErrorActionPreference = 'Stop'
$root = (Resolve-Path "$PSScriptRoot/../..").Path
$env:Path = "$env:ProgramFiles\Go\bin;$env:Path;" + [Environment]::GetEnvironmentVariable("Path","Machine") + ";" + [Environment]::GetEnvironmentVariable("Path","User")
if (!(Get-Command npm.cmd -ErrorAction SilentlyContinue)) { throw "Node.js and npm are required" }
Push-Location $root
try {
    $dirs = @('web-market','tools/market-local')
    if ($Browser) { $Check = $true; $FullIM = $true }
    if (!$Light) { $FullIM = $true }
    if ($Light -and $FullIM) { throw 'Light runs without friend and group chat. Remove -Light for full or browser tests.' }
    foreach ($dir in $dirs) {
        if (!(Test-Path "$dir/node_modules") -or ($dir -eq 'web-market' -and !(Test-Path "$dir/node_modules/react-dom")) -or ($dir -eq 'tools/market-local' -and (!(Test-Path "$dir/node_modules/ws") -or !(Test-Path "$dir/node_modules/mongodb") -or !(Test-Path "$dir/node_modules/playwright-core")))) {
            npm.cmd ci --prefix $dir --ignore-scripts --no-audit --no-fund
            if ($LASTEXITCODE) { throw "npm ci failed in $dir" }
        }
    }
    $bin = if ($Check) { 'bin/market-check' } else { 'bin/market-local' }
    New-Item -ItemType Directory -Force $bin | Out-Null
    foreach ($service in 'user','account','promotion','trade') {
        foreach ($kind in 'rpc','api') {
            go build -o "$bin/$service-$kind.exe" "./apps/$service/$kind"
            if ($LASTEXITCODE) { throw "build failed for $service-$kind" }
        }
    }
    $extra = @('social/rpc','im/ws')
    if ($FullIM) { $extra += @('social/api','im/rpc','im/api') }
    foreach ($service in $extra) {
        $name = $service.Replace('/','-')
        go build -o "$bin/$name.exe" "./apps/$service"
        if ($LASTEXITCODE) { throw "build failed for $service" }
    }
    $options = @()
    if ($Check) { $options += '--check' }
    if ($FullIM) { $options += '--full' }
    if ($Browser) { $options += '--browser' }
    node tools/market-local/start.cjs @options
    if ($LASTEXITCODE) { throw 'Market did not finish successfully' }
} finally { Pop-Location }
