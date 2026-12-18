# PowerShell入口：自动创建测试账号，与指定已有用户建立好友关系，再集中发送消息。
[CmdletBinding()]
param(
    [ValidateRange(1, 10000)]
    [int]$UserCount = 100,
    [ValidateRange(1, [long]::MaxValue)]
    [long]$TargetUserId = 17,
    [ValidateSet('all', 'prepare', 'run')]
    [string]$Mode = 'all',
    [string]$Duration = '1m',
    [string]$Interval = '5s',
    [string]$PhonePrefix = '',
    [string]$Accounts = '',
    [string]$UserApi = 'http://localhost:8888',
    [string]$SocialApi = 'http://localhost:8889',
    [string]$WebSocketUrl = 'ws://localhost:8890/ws',
    [string]$Origin = 'http://localhost:3000',
    [string]$GoExecutable = 'go'
)

$ErrorActionPreference = 'Stop'

function Set-TestPasswordIfMissing([string]$Name, [string]$Prompt) {
    if ([string]::IsNullOrWhiteSpace([Environment]::GetEnvironmentVariable($Name, 'Process'))) {
        $secureInput = Read-Host $Prompt -AsSecureString
        $credential = [System.Net.NetworkCredential]::new('', $secureInput)
        [Environment]::SetEnvironmentVariable($Name, $credential.Password, 'Process')
    }
}

if (!(Get-Command $GoExecutable -ErrorAction SilentlyContinue)) {
    throw '未找到Go，请安装Go，或使用-GoExecutable指定go.exe绝对路径。'
}

if ([string]::IsNullOrWhiteSpace($env:BAIYUN_LOADTEST_TARGET_PHONE)) {
    $env:BAIYUN_LOADTEST_TARGET_PHONE = Read-Host "输入已有用户$TargetUserId 的登录手机号"
}
Set-TestPasswordIfMissing 'BAIYUN_LOADTEST_TARGET_PASSWORD' "输入用户$TargetUserId 的登录密码"
Set-TestPasswordIfMissing 'BAIYUN_LOADTEST_PASSWORD' '设置这一批测试账号的专用密码（再次运行请使用同一密码）'

if (!$PhonePrefix) { $PhonePrefix = "lt$TargetUserId" }
if (!$Accounts) { $Accounts = "tools/ws-loadtest/hub-$TargetUserId-accounts.local.json" }
$projectDirectory = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
$goArguments = @(
    'run', './tools/ws-loadtest',
    '-mode', $Mode, '-users', [string]$UserCount,
    '-target-id', [string]$TargetUserId,
    '-phone-prefix', $PhonePrefix, '-accounts', $Accounts,
    '-duration', $Duration, '-interval', $Interval,
    '-user-api', $UserApi, '-social-api', $SocialApi,
    '-ws', $WebSocketUrl, '-origin', $Origin
)

Write-Host "测试账号数=$UserCount；目标用户ID=$TargetUserId；模式=$Mode"
Write-Host '账号和双向好友关系由程序自动准备；目标用户仅接收，程序不会代替其自动回复。'
Push-Location $projectDirectory
try {
    & $GoExecutable @goArguments
    if ($LASTEXITCODE -ne 0) { throw "压测工具退出码=$LASTEXITCODE，请检查上方结果。" }
} finally {
    Pop-Location
}
