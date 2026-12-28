@echo off
chcp 65001 >nul
setlocal enabledelayedexpansion

echo ============================================
echo   Flash Notify - 卸载脚本
echo ============================================
echo.

set "INSTALL_DIR=%USERPROFILE%\bin"
set "EXE_PATH=%INSTALL_DIR%\flash_notify.exe"

:: ==============================================
:: 删除 exe 文件
:: ==============================================
if exist "%EXE_PATH%" (
    echo [1/2] 删除 %EXE_PATH%...
    del /F /Q "%EXE_PATH%" >nul 2>&1
    if errorlevel 1 (
        echo [错误] 删除文件失败！
        exit /b 1
    )
    echo       已删除
) else (
    echo [1/2] %EXE_PATH% 不存在，跳过
)

:: ==============================================
:: 从 PATH 中移除（询问用户）
:: ==============================================
echo.
echo [2/2] 是否从用户 PATH 中移除 %INSTALL_DIR% ?
echo.
echo   Y = 移除 PATH 条目（如果该目录下没有其他工具）
echo   N = 保留 PATH 不变（默认，安全选项）
echo.
set /p CONFIRM="请输入 (Y/N) [N]: "

if /i "!CONFIRM!"=="Y" (
    :: 使用 PowerShell 进行 PATH 清理（CMD 难以安全操作）
    echo.
    echo       正在使用 PowerShell 清理 PATH...
    powershell -Command ^
        "$dir = '%INSTALL_DIR%';" ^
        "$path = [Environment]::GetEnvironmentVariable('PATH', 'User');" ^
        "if ($path) {" ^
        "  $entries = $path -split ';' ^| Where-Object { $_.Trim() -ne $dir -and $_.Trim() -ne ([Environment]::ExpandEnvironmentVariables($dir)) };" ^
        "  $newPath = $entries -join ';';" ^
        "  [Environment]::SetEnvironmentVariable('PATH', $newPath, 'User');" ^
        "  Write-Host '       PATH 已更新';" ^
        "}"

    if errorlevel 1 (
        echo [警告] PATH 清理可能失败，请手动检查用户环境变量
    )
) else (
    echo       跳过 PATH 修改（%INSTALL_DIR% 保留在 PATH 中）
)

:: ==============================================
:: 清理空目录（如果 %USERPROFILE%\bin 为空）
:: ==============================================
dir /b "%INSTALL_DIR%\*" >nul 2>&1
if errorlevel 1 (
    echo.
    echo       安装目录 %INSTALL_DIR% 为空，正在删除...
    rmdir "%INSTALL_DIR%" >nul 2>&1
    if errorlevel 1 (
        echo       目录删除失败（可能有隐藏文件）
    ) else (
        echo       目录已删除
    )
)

echo.
echo ============================================
echo   卸载完成！
echo ============================================

endlocal
