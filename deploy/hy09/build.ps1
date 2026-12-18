$ErrorActionPreference='Stop'
$root=(Resolve-Path "$PSScriptRoot/../..").Path
Push-Location $root
$oldLight=$env:VITE_MARKET_LIGHT
$oldOS=$env:GOOS
$oldArch=$env:GOARCH
$oldCgo=$env:CGO_ENABLED
try {
    $name="hy09-"+(Get-Date -Format 'yyyyMMdd-HHmmss')
    $out=Join-Path $root "bin/hy09/$name"
    New-Item -ItemType Directory "$out/bin" |Out-Null
    if (!(Test-Path web-market/node_modules/react-dom)) {
        npm.cmd ci --prefix web-market --ignore-scripts --no-audit --no-fund
        if ($LASTEXITCODE){throw "npm ci failed"}
    }
    $env:VITE_MARKET_LIGHT="0"
    npm.cmd run build --prefix web-market
    if ($LASTEXITCODE){throw "frontend build failed"}
    Copy-Item web-market/dist "$out/site" -Recurse
    Copy-Item "$PSScriptRoot/etc" "$out/etc" -Recurse
    foreach ($f in 'site.conf','compose.yaml','release.sh','site.py'){
        $content=[IO.File]::ReadAllText("$PSScriptRoot/$f").Replace("`r`n","`n")
        [IO.File]::WriteAllText("$out/$f",$content,[Text.UTF8Encoding]::new($false))
    }
    foreach ($f in 'account/rpc/models/account.sql','account/rpc/models/inquiry.sql','promotion/rpc/models/promotion.sql','trade/rpc/models/trade.sql'){
        New-Item -ItemType Directory -Force (Split-Path "$out/apps/$f") |Out-Null
        Copy-Item "apps/$f" "$out/apps/$f"
    }
    $env:GOOS="linux";$env:GOARCH="amd64";$env:CGO_ENABLED="0"
    foreach($service in 'account/rpc','account/api','promotion/rpc','promotion/api','trade/rpc','trade/api','im/ws','hy-migrate'){
        $pkg=if ($service -eq 'hy-migrate') {"./tools/$service"} else {"./apps/$service"}
        $file=$service.Replace('/','-')
        go build -trimpath -ldflags="-s -w" -o "$out/bin/$file" $pkg
        if ($LASTEXITCODE) {throw "build failed: $service"}
    }
    $sums=Get-ChildItem $out -File -Recurse|ForEach-Object{
        $rel=$_.FullName.Substring($out.Length+1).Replace('\','/')
        (Get-FileHash -Algorithm SHA256 $_.FullName).Hash.ToLower()+"  "+$rel
    }
    [IO.File]::WriteAllText("$out/SHA256SUMS",($sums -join "`n")+"`n",[Text.UTF8Encoding]::new($false))
    tar.exe -czf "$out.tar.gz" -C (Split-Path $out) $name
    if($LASTEXITCODE){throw "archive failed"}
    Write-Output "$out.tar.gz"
    Get-FileHash "$out.tar.gz" | Format-List Hash
} finally {
    $env:VITE_MARKET_LIGHT=$oldLight
    $env:GOOS=$oldOS;$env:GOARCH=$oldArch;$env:CGO_ENABLED=$oldCgo
    Pop-Location
}
