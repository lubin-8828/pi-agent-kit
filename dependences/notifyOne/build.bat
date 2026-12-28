@echo off
chcp 65001 >nul
setlocal

echo ============================================
echo   Flash Notify - 一键编译脚本
echo ============================================
echo.

:: 检查 Go 环境
where go >nul 2>&1
if errorlevel 1 (
    echo [错误] 未找到 Go 编译器，请先安装 Go: https://go.dev/dl/
    exit /b 1
)

:: 检查 rsrc（图标嵌入工具）
set "RSRC=%USERPROFILE%\go\bin\rsrc.exe"
if not exist "%RSRC%" (
    echo [提示] 未找到 rsrc，正在安装（用于嵌入图标）...
    go install github.com/akavel/rsrc@latest
    if errorlevel 1 (
        echo [警告] rsrc 安装失败，将编译无图标版本
        set "RSRC="
    )
)

:: 生成图标资源文件
if defined RSRC (
    echo [1/4] 生成图标资源 rsrc.syso...
    "%RSRC%" -ico assets\icon_c_bolt.ico -o rsrc.syso
    if errorlevel 1 (
        echo [警告] 图标资源生成失败，继续编译无图标版本
    )
) else (
    echo [1/4] 跳过图标资源生成
)

echo [2/4] 编译 flash_notify.exe...
go build -ldflags="-s -w" -o flash_notify.exe
if errorlevel 1 (
    echo [错误] 主程序编译失败！
    exit /b 1
)

echo [3/4] 准备 setup 源码并生成其图标资源...
copy /Y flash_notify.exe setup\flash_notify.exe >nul
if defined RSRC (
    "%RSRC%" -ico assets\icon_c_bolt.ico -o setup\rsrc.syso
)

echo [4/4] 编译 setup.exe (安装程序)...
cd setup
go build -ldflags="-s -w" -o setup.exe
if errorlevel 1 (
    echo [错误] 安装程序编译失败！
    cd ..
    exit /b 1
)
cd ..
copy /Y setup\setup.exe setup.exe >nul

echo.
echo ============================================
echo   编译完成！
echo ============================================
echo.
echo 产物:
echo   flash_notify.exe  - 主程序（含图标）
echo   setup.exe          - 安装程序（含图标，内嵌主程序）
echo.
echo 发布时只需提供 setup.exe 即可。
echo.

endlocal
