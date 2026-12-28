# Flash Notify - PowerShell 安装脚本
# 用法: powershell -ExecutionPolicy Bypass -File scripts\install.ps1
#      powershell -ExecutionPolicy Bypass -File scripts\install.ps1 -DevMode

param(
    [switch]$DevMode = $false   # 开发模式：仅编译到当前目录，不安装
)

$ErrorActionPreference = "Stop"

# ==============================================
# 配置
# ==============================================
$ScriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$ProjectDir = Split-Path -Parent $ScriptDir
$ExeName = "flash_notify.exe"
$InstallDir = "$env:USERPROFILE\bin"

Write-Host "============================================" -ForegroundColor Cyan
Write-Host "  Flash Notify - 安装脚本 (PowerShell)" -ForegroundColor Cyan
Write-Host "============================================" -ForegroundColor Cyan
Write-Host ""

# ==============================================
# 辅助函数
# ==============================================

function Write-Step {
    param([int]$Step, [string]$Text)
    Write-Host "[$Step/4] $Text" -ForegroundColor Yellow
}

function Write-Ok {
    Write-Host "       ✓ $args" -ForegroundColor Green
}

function Write-Err {
    Write-Host "[错误] $args" -ForegroundColor Red
}

function Write-Warn {
    Write-Host "[警告] $args" -ForegroundColor Magenta
}

# ==============================================
# Step 1: 编译
# ==============================================
Write-Step -Step 1 -Text "准备可执行文件..."

$SourceExe = Join-Path $ProjectDir $ExeName

if (-not (Test-Path $SourceExe)) {
    Write-Host "       未找到预编译的 exe，正在编译..."

    $goCmd = Get-Command go -ErrorAction SilentlyContinue
    if (-not $goCmd) {
        Write-Err "未找到 Go 编译器，且没有预编译的 flash_notify.exe"
        Write-Host ""
        Write-Host "解决方案:" -ForegroundColor White
        Write-Host "  1. 安装 Go: https://go.dev/dl/"
        Write-Host "  2. 或者将预编译的 flash_notify.exe 放到项目目录"
        exit 1
    }

    Push-Location $ProjectDir
    try {
        $result = & go build -ldflags="-s -w" -o $ExeName 2>&1
        if ($LASTEXITCODE -ne 0) {
            Write-Err "编译失败: $result"
            exit 1
        }
    }
    finally {
        Pop-Location
    }
    Write-Ok "编译成功"
}
else {
    Write-Ok "找到预编译文件，跳过编译"
}

# 开发模式：仅编译，不安装
if ($DevMode) {
    Write-Host ""
    Write-Host "开发模式: exe 已编译到项目目录" -ForegroundColor Green
    Write-Host "  文件: $SourceExe" -ForegroundColor White
    Write-Host "  测试: .\$ExeName #55bd58" -ForegroundColor White
    exit 0
}

# ==============================================
# Step 2: 创建安装目录
# ==============================================
Write-Step -Step 2 -Text "安装目录: $InstallDir"

if (-not (Test-Path $InstallDir)) {
    New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
    Write-Ok "目录已创建"
}
else {
    Write-Ok "目录已存在"
}

# ==============================================
# Step 3: 复制文件
# ==============================================
Write-Step -Step 3 -Text "安装 flash_notify.exe..."

$DestExe = Join-Path $InstallDir $ExeName
Copy-Item -Path $SourceExe -Destination $DestExe -Force
Write-Ok "已安装到 $DestExe"

# ==============================================
# Step 4: 配置 PATH
# ==============================================
Write-Step -Step 4 -Text "配置 PATH 环境变量..."

$userPath = [Environment]::GetEnvironmentVariable("PATH", "User") ?? ""

# 规范化路径（展开 %USERPROFILE% 等变量）
$normalizedInstallDir = [System.Environment]::ExpandEnvironmentVariables($InstallDir)

# 解析当前 PATH 为路径列表
$pathEntries = $userPath -split ';' | Where-Object { $_ -ne "" } | ForEach-Object {
    [System.Environment]::ExpandEnvironmentVariables($_.Trim())
}

$alreadyInPath = $pathEntries -contains $normalizedInstallDir -or
                 $pathEntries -contains $InstallDir

if ($alreadyInPath) {
    Write-Ok "PATH 中已包含 $InstallDir，无需修改"
}
else {
    Write-Host "       正在添加到用户 PATH..."

    # 使用 SetEnvironmentVariable 避免 setx 的 1024 字符限制
    $newPath = if ($userPath) { "$userPath;$InstallDir" } else { $InstallDir }

    try {
        [Environment]::SetEnvironmentVariable("PATH", $newPath, "User")
        Write-Ok "PATH 已更新"

        # 同步更新当前进程的 PATH（当前窗口立即可用）
        $env:PATH = "$env:PATH;$InstallDir"
        Write-Ok "当前窗口 PATH 已刷新（无需重新打开终端）"
    }
    catch {
        Write-Warn "自动添加 PATH 失败: $_"
        Write-Warn "请手动将以下目录添加到用户 PATH: $InstallDir"
    }
}

# ==============================================
# 验证安装
# ==============================================
Write-Host ""
Write-Host "============================================" -ForegroundColor Cyan
Write-Host "  安装完成！" -ForegroundColor Green
Write-Host "============================================" -ForegroundColor Cyan
Write-Host ""

Write-Host "使用方法:" -ForegroundColor White
Write-Host "  flash_notify #55bd58" -ForegroundColor Gray
Write-Host ""

# 立即尝试测试（使用完整路径）
Write-Host "快速测试:" -ForegroundColor White
Write-Host "  & `"$DestExe`" #55bd58" -ForegroundColor Gray
Write-Host ""

# 检查是否当前窗口可用
$currentExe = Get-Command $ExeName -ErrorAction SilentlyContinue
if ($currentExe) {
    Write-Host "✓ flash_notify 当前窗口已可用" -ForegroundColor Green
}
else {
    Write-Host "注意: 新终端窗口才能使用 flash_notify 命令" -ForegroundColor Yellow
    Write-Host "      或使用完整路径: $DestExe" -ForegroundColor Yellow
}
