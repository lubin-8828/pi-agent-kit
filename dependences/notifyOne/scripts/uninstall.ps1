# Flash Notify - PowerShell 卸载脚本
# 用法: powershell -ExecutionPolicy Bypass -File scripts\uninstall.ps1

param(
    [switch]$Force = $false,      # 强制模式：不询问直接移除
    [switch]$KeepPath = $false    # 保留 PATH，仅删除文件
)

$ErrorActionPreference = "Stop"

$ExeName = "flash_notify.exe"
$InstallDir = "$env:USERPROFILE\bin"
$ExePath = Join-Path $InstallDir $ExeName

Write-Host "============================================" -ForegroundColor Cyan
Write-Host "  Flash Notify - 卸载脚本 (PowerShell)" -ForegroundColor Cyan
Write-Host "============================================" -ForegroundColor Cyan
Write-Host ""

# ==============================================
# 删除 exe
# ==============================================
Write-Host "[1/2] 删除可执行文件..." -ForegroundColor Yellow

if (Test-Path $ExePath) {
    Remove-Item -Path $ExePath -Force
    Write-Host "       ✓ 已删除 $ExePath" -ForegroundColor Green
}
else {
    Write-Host "       - 文件不存在，跳过: $ExePath" -ForegroundColor Gray
}

# ==============================================
# 处理 PATH
# ==============================================
Write-Host "[2/2] 处理 PATH 环境变量..." -ForegroundColor Yellow

if ($KeepPath) {
    Write-Host "       - 跳过 PATH 修改（-KeepPath 参数）" -ForegroundColor Gray
}
else {
    $removeFromPath = $Force

    if (-not $Force) {
        $choice = Read-Host "       是否从用户 PATH 中移除 $InstallDir ? (Y/N) [N]"
        $removeFromPath = $choice -eq 'Y' -or $choice -eq 'y'
    }

    if ($removeFromPath) {
        $userPath = [Environment]::GetEnvironmentVariable("PATH", "User") ?? ""
        $normalizedDir = [System.Environment]::ExpandEnvironmentVariables($InstallDir)

        # 解析并过滤 PATH 条目
        $entries = $userPath -split ';' |
            Where-Object { $_.Trim() -ne "" } |
            Where-Object {
                $expanded = [System.Environment]::ExpandEnvironmentVariables($_.Trim())
                $expanded -ne $InstallDir -and $expanded -ne $normalizedDir
            }

        $newPath = $entries -join ';'

        if ($newPath -ne $userPath) {
            [Environment]::SetEnvironmentVariable("PATH", $newPath, "User")
            Write-Host "       ✓ PATH 已更新（已移除 $InstallDir）" -ForegroundColor Green
        }
        else {
            Write-Host "       - PATH 中没有找到 $InstallDir" -ForegroundColor Gray
        }
    }
    else {
        Write-Host "       - 跳过 PATH 修改" -ForegroundColor Gray
    }
}

# ==============================================
# 清理空目录
# ==============================================
if (Test-Path $InstallDir) {
    $isEmpty = @(Get-ChildItem -Path $InstallDir -Force -ErrorAction SilentlyContinue).Count -eq 0
    if ($isEmpty) {
        Write-Host ""
        Write-Host "       安装目录 $InstallDir 为空，正在删除..." -ForegroundColor Gray
        try {
            Remove-Item -Path $InstallDir -Force
            Write-Host "       ✓ 目录已删除" -ForegroundColor Green
        }
        catch {
            Write-Host "       - 目录删除失败: $_" -ForegroundColor Yellow
        }
    }
}

# ==============================================
# 完成
# ==============================================
Write-Host ""
Write-Host "============================================" -ForegroundColor Cyan
Write-Host "  卸载完成！" -ForegroundColor Green
Write-Host "============================================" -ForegroundColor Cyan
