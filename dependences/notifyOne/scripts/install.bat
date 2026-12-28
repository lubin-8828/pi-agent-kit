@echo off
chcp 65001 >nul
setlocal enabledelayedexpansion

echo ============================================
echo   Flash Notify - 安装脚本
echo ============================================
echo.

:: ==============================================
:: Step 1: 编译（如果需要）
:: ==============================================
set "EXE_PATH=%CD%\flash_notify.exe"

if not exist "%EXE_PATH%" (
    echo [1/4] 未找到预编译的 exe，正在编译...

    where go >nul 2>&1
    if errorlevel 1 (
        echo [错误] 未找到 Go 编译器，且没有预编译的 flash_notify.exe
        echo.
        echo 解决方案:
        echo   1. 安装 Go: https://go.dev/dl/
        echo   2. 或者将预编译的 flash_notify.exe 放到当前目录
        exit /b 1
    )

    go build -ldflags="-s -w" -o flash_notify.exe
    if errorlevel 1 (
        echo [错误] 编译失败！
        exit /b 1
    )
    echo       编译成功
) else (
    echo [1/4] 找到预编译的 flash_notify.exe，跳过编译
)

:: ==============================================
:: Step 2: 创建安装目录
:: ==============================================
set "INSTALL_DIR=%USERPROFILE%\bin"

echo [2/4] 安装目录: %INSTALL_DIR%
if not exist "%INSTALL_DIR%" (
    mkdir "%INSTALL_DIR%" >nul 2>&1
    if errorlevel 1 (
        echo [错误] 无法创建目录: %INSTALL_DIR%
        exit /b 1
    )
    echo       目录已创建
) else (
    echo       目录已存在
)

:: ==============================================
:: Step 3: 复制文件
:: ==============================================
echo [3/4] 正在安装 flash_notify.exe...
copy /Y "%EXE_PATH%" "%INSTALL_DIR%\flash_notify.exe" >nul
if errorlevel 1 (
    echo [错误] 文件复制失败！
    exit /b 1
)
echo       已安装到 %INSTALL_DIR%\flash_notify.exe

:: ==============================================
:: Step 4: 配置 PATH
:: ==============================================
echo [4/4] 配置 PATH 环境变量...

:: 检查 PATH 中是否已包含安装目录
set "PATH_CHECK=!PATH:%INSTALL_DIR%=!"
if "!PATH_CHECK!"=="!PATH!" (
    :: 目录不在 PATH 中，需要添加
    echo       正在添加到用户 PATH...

    :: 检测 PATH 长度（setx 有 1024 字符限制）
    call :strlen "!PATH!;%INSTALL_DIR%" PATH_LEN
    if !PATH_LEN! GTR 1024 (
        echo.
        echo [警告] 当前 PATH 长度 (!PATH_LEN! 字符) 超过 setx 的 1024 字符限制。
        echo         为避免截断 PATH，请使用 PowerShell 安装脚本:
        echo.
        echo           powershell -ExecutionPolicy Bypass -File scripts\install.ps1
        echo.
        echo          setx 方式已跳过，exe 文件已安装到 %INSTALL_DIR%
        echo          请手动将 %INSTALL_DIR% 添加到用户 PATH 环境变量。
        echo.
        goto :verify
    )

    setx PATH "!PATH!;%INSTALL_DIR%" >nul
    if errorlevel 1 (
        echo [警告] 自动添加 PATH 失败，请手动添加 %INSTALL_DIR% 到 PATH
    ) else (
        echo        PATH 已更新（注意：新终端窗口才会生效）
    )
) else (
    echo       PATH 中已包含 %INSTALL_DIR%，无需修改
)

:verify
:: ==============================================
:: 验证安装
:: ==============================================
echo.
echo ============================================
echo   安装完成！
echo ============================================
echo.
echo 使用方法:
echo   flash_notify #55bd58
echo.
echo 注意: 如果刚添加了 PATH，请重新打开 CMD/PowerShell 窗口后使用。
echo.
echo 测试命令:
echo   "%INSTALL_DIR%\flash_notify" #55bd58
echo.

endlocal
exit /b 0

:: 计算字符串长度的函数
:strlen
set "s=%~1"
set "len=0"
if defined s (
    set "s=%s:"=%"
    :loop
    if defined s (
        set "s=%s:~1%"
        set /a len+=1
        goto :loop
    )
)
set "%~2=%len%"
exit /b
