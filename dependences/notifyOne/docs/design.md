# Flash Notify 详细设计文档

## 1. 概述

`flash_notify` 是一个 Windows 平台命令行工具，在屏幕四周显示指定颜色的渐变闪烁边框，用于视觉通知提醒。

- **调用方式**: `flash_notify #55bd58`
- **效果**: 所有显示器屏幕四周同时闪烁 3 次，每次亮 110ms，间隔灭 110ms
- **样式**: 15 像素宽色带，外 50% 宽度实色，内 50% 宽度线性渐隐到完全透明
- **分发方式**: 单个 `setup.exe` 图形化安装程序（选择目录、自动配置 PATH、注册 Windows 卸载项）

### 当前参数一览

| 参数 | 值 | 代码位置 |
|------|-----|----------|
| 边框宽度 | 15 px | `main.go` `BORDER_WIDTH` |
| 闪烁次数 | 3 次 | `main.go` `FLASH_COUNT` |
| 每次亮时长 | 110 ms | `main.go` `FLASH_ON_MS` |
| 每次灭时长 | 110 ms | `main.go` `FLASH_OFF_MS` |
| 总耗时 | 约 550 ms（亮110→灭110→亮110→灭110→亮110） | — |
| 渐变曲线 | 前 50% 实色 + 后 50% 线性渐隐 | `buildGradientBitmap()` |

---

## 2. 技术架构

```
┌──────────────┐      ┌──────────────────────────────────┐
│  CMD / PS    │─────▶│  flash_notify.exe (Go 编译)       │
│  用户调用     │      │                                  │
└──────────────┘      │  1. 解析颜色参数                  │
                      │  2. 枚举所有显示器                 │
                      │  3. 为每个显示器创建分层透明窗口    │
                      │  4. 绘制渐变边框 bitmap (预乘alpha) │
                      │  5. 执行闪烁时序                  │
                      │  6. 清理资源并退出                │
                      └──────────────────────────────────┘

┌──────────────┐      ┌──────────────────────────────────┐
│  用户双击     │─────▶│  setup.exe (内嵌 flash_notify.exe)│
│              │      │                                  │
└──────────────┘      │  1. SHBrowseForFolder 选目录      │
                      │  2. 释放 flash_notify.exe         │
                      │  3. 释放自身副本为 uninstall.exe   │
                      │  4. 注册表写 PATH                 │
                      │  5. 注册 Windows 卸载项            │
                      │  6. 广播 WM_SETTINGCHANGE          │
                      └──────────────────────────────────┘
```

### 技术选型

| 项目 | 选择 | 理由 |
|------|------|------|
| 语言 | Go 1.26+ | 编译为单个 exe，启动 <50ms，零运行时依赖 |
| 窗口 | Win32 Layered Window | 支持 per-pixel alpha 透明，系统原生 |
| 图形 | GDI DIB Section (top-down, 32bpp) | 直接内存操作像素 |
| 显示器 | EnumDisplayMonitors | 准确获取所有显示器位置和尺寸 |
| 图标 | Python SDF 渲染 + 手动构造 ICO + rsrc 嵌入 | 全尺寸抗锯齿，绕过 Pillow ICO bug |
| 安装包 | Go 编写的 setup.exe（embed 内嵌主程序） | 图形化目录选择，无需第三方打包工具 |

---

## 3. 主程序详细设计

### 3.1 整体流程

```
main()
  │
  ├── ParseColor(args)           // 解析 #RRGGBB 颜色
  ├── SetProcessDPIAware()       // 设置 DPI 感知
  ├── EnumMonitors()             // 枚举显示器 → []MonitorInfo
  │
  ├── For each monitor:
  │     ├── RegisterWindowClass()
  │     ├── CreateLayeredWindow()   // WS_EX_LAYERED|TRANSPARENT|TOPMOST|TOOLWINDOW|NOACTIVATE
  │     ├── buildGradientBitmap()   // top-down DIB + 预乘 alpha
  │     ├── UpdateLayeredWindow()   // 设置内容（窗口自动可见）
  │     └── hide()                  // ★ 立即隐藏（关键）
  │
  ├── FlashLoop × 3
  │     ├── showAll()  → Sleep(110ms)
  │     ├── hideAll()  → Sleep(110ms)   // 最后一次不 sleep
  │
  └── Cleanup()                  // DeleteDC / DeleteObject / DestroyWindow
```

### 3.2 显示器枚举

使用 `EnumDisplayMonitors` + 回调收集所有显示器：

```
EnumDisplayMonitors(NULL, NULL, MonitorEnumProc, 0)
    └── MonitorEnumProc(hMonitor, hdc, lprcMonitor, dwData)
          ├── GetMonitorInfoW(hMonitor, &MONITORINFOEX)
          ├── 收集 RcMonitor（显示器完整矩形，虚拟屏幕坐标系）
          └── return 1 (继续枚举)
```

- 使用 `RcMonitor`（而非 `RcWork`）以覆盖任务栏区域
- 枚举失败时降级：用 `GetSystemMetrics(SM_X/Y/CX/CYVIRTUALSCREEN)` 取虚拟屏幕整体
- Go 侧通过 `syscall.NewCallback` 创建回调，结果存入全局切片

### 3.3 窗口创建

#### 窗口样式

```go
CreateWindowExW(
    WS_EX_LAYERED      // 0x00080000 - 分层窗口（per-pixel alpha）
  | WS_EX_TRANSPARENT  // 0x00000020 - 鼠标穿透（不拦截点击）
  | WS_EX_TOPMOST      // 0x00000008 - 置顶
  | WS_EX_TOOLWINDOW   // 0x00000080 - 不在任务栏显示
  | WS_EX_NOACTIVATE,  // 0x08000000 - 不激活（不抢焦点）
    className, "", WS_POPUP,
    x, y, w, h, ...)
```

#### ★ 分层窗口的三个关键实现要点（踩过的坑）

**① DIB 必须是 top-down（`BiHeight` 为负值）**

`UpdateLayeredWindow` 要求 top-down 位图。若使用 bottom-up（正值高度），
渲染结果完全错乱（表现为全屏幕都是颜色而非仅边框）。

```go
bih := BITMAPINFOHEADER{
    BiWidth:  width,
    BiHeight: -height,   // ★ 负值 = top-down
    BiBitCount: 32,
    BiCompression: BI_RGB,
}
```

**② 必须使用预乘 alpha（premultiplied alpha）**

`BLENDFUNCTION.AlphaFormat = AC_SRC_ALPHA` 要求 RGB 已预乘 alpha。
否则 per-pixel alpha 不被正确处理（同样导致全屏显示颜色）。

```go
a := uint32(alpha)
premulB := byte(uint32(b) * a / 255)
premulG := byte(uint32(g) * a / 255)
premulR := byte(uint32(r) * a / 255)
pixel = premulB | premulG<<8 | premulR<<16 | a<<24   // BGRA
```

**③ UpdateLayeredWindow 会自动显示窗口**

调用后窗口立即可见，因此创建完成后必须马上 `hide()`，
等待闪烁循环统一控制节奏。

#### 显示/隐藏控制

```go
func (fw *FlashWindow) show() {
    // SetWindowPos 对分层窗口的显示控制比 ShowWindow 更可靠
    SetWindowPos(hwnd, HWND_TOPMOST, 0,0,0,0,
        SWP_NOACTIVATE|SWP_NOMOVE|SWP_NOSIZE|SWP_SHOWWINDOW)
}

func (fw *FlashWindow) hide() {
    ShowWindow(hwnd, SW_HIDE)
}
```

### 3.4 渐变边框绘制算法

#### 距离计算

对每个像素 `(px, py)` 计算到屏幕四条边缘的最短距离：

```
minDist = min(py, height-1-py, px, width-1-px)
```

#### 透明度曲线（前 50% 实色 + 后 50% 线性渐隐）

```
不透明度
100% ┤███████████████████
     │                   ╲
     │                     ╲
 50% ┤                       ╲
     │                         ╲
  0% ┤                           ╲█
     └─────────────────────────────────
     0%        50%               100%
     ←外缘（屏幕边缘）       内缘→

     |←  实色带  →|←  线性渐隐  →|
```

```go
t := float64(minDist) / float64(BORDER_WIDTH)  // 0=外缘 1=内缘
af := 2.0 * (1.0 - t)                          // t≤0.5 时 ≥1
if af > 1.0 { af = 1.0 }                       // 截断为不透明
alpha := byte(af * 255)
```

#### 角部处理

角部区域 `minDist` 取较近边的距离，形成自然的直角过渡（与四条边风格统一）。

#### 位图填充

- top-down：第 0 行 = 屏幕顶部，无需行翻转
- 像素格式 BGRA（预乘），通过 `unsafe.Slice` 直接操作 `CreateDIBSection` 返回的内存

### 3.5 时序控制

```
T=0ms     showAll()    [第1次亮]
T=110ms   hideAll()
T=220ms   showAll()    [第2次亮]
T=330ms   hideAll()
T=440ms   showAll()    [第3次亮]
T=550ms   hideAll() → Cleanup() → Exit
```

```go
for i := 0; i < FLASH_COUNT; i++ {
    showAllWindows(windows)
    time.Sleep(FLASH_ON_MS * time.Millisecond)
    hideAllWindows(windows)
    if i < FLASH_COUNT-1 {
        time.Sleep(FLASH_OFF_MS * time.Millisecond)
    }
}
```

### 3.6 颜色解析

| 输入格式 | 示例 |
|----------|------|
| `#RRGGBB` | `#55bd58`（大小写均可） |
| `RRGGBB` | `55bd58` |
| `0xRRGGBB` | `0x55bd58` |

```go
s = TrimPrefix(s, "#"); s = TrimPrefix(s, "0x")
val, _ := strconv.ParseUint(s, 16, 32)
r, g, b = byte(val>>16), byte(val>>8), byte(val)
```

退出码约定：`0`=正常，`1`=无参数，`2`=颜色格式错误，`3`=无法创建窗口。

---

## 4. 图标系统设计

### 4.1 设计

- **边框**：紫色 `#8B5CF6` 渐变（与程序"前50%实色+后50%渐隐"曲线一致）
- **中心图案**：暗金色 `#B8860B` 闪电（点题 "flash"）
- **背景**：深色 `#12161C` 圆角矩形
- **尺寸**：16/32/48/64/128/256 共 6 档，小尺寸自动加粗边框比例保证辨识度

### 4.2 渲染管线（`assets/generate_icons.py`）

```
SDF（圆角矩形有向距离场，numpy 向量化）
   → 4x 超采样渲染
   → 边框渐变 / 背景 / 闪电多边形合成
   → LANCZOS 缩小到目标尺寸
   → 手动构造 ICO 文件
```

**★ 为什么手动构造 ICO**：Pillow 12 的 ICO 保存存在缺陷（`sizes`/`append_images`
均只写入 16x16 一档）。ICO 格式简单（6 字节头 + 每图 16 字节目录项 + PNG 数据），
直接手工拼装，所有尺寸以 PNG-in-ICO 存储（Vista+ 原生支持）。

### 4.3 嵌入 Go exe（rsrc）

```bash
go install github.com/akavel/rsrc@latest
rsrc -ico assets/icon_c_bolt.ico -o rsrc.syso   # 放在 main package 目录
go build                                          # 链接器自动嵌入 .rsrc 段
```

主程序与 setup 各自持有一份 `rsrc.syso`。验证方式：

```powershell
[System.Drawing.Icon]::ExtractAssociatedIcon("flash_notify.exe").ToBitmap().Save("out.png")
```

---

## 5. 安装程序设计（setup.exe）

### 5.1 架构

- Go 编写，`//go:embed flash_notify.exe` 将主程序嵌入安装包
- **安装/卸载一体**：无参数运行 → 安装；`/u` 参数或文件名为 `uninstall*.exe` → 卸载
- 安装时将自身复制为安装目录下的 `uninstall.exe`，实现自包含卸载

### 5.2 安装流程

```
1. SetProcessDPIAware
2. 检测已安装？（读注册表卸载项 InstallLocation）
   └─ 是 → 提示：覆盖 / 先卸载 / 退出
3. SHBrowseForFolderW 弹出目录选择对话框
   （默认 %LOCALAPPDATA%\Programs\flash_notify，
     通过 BFFM_SETSELECTIONW 回调设置初始目录）
4. MkdirAll 创建目录
5. 释放 flash_notify.exe（embed 数据写盘）
6. 复制自身 → uninstall.exe
7. 注册表 HKCU\Environment\PATH 追加安装目录（已存在则跳过）
8. 写卸载注册表项
9. SendMessageTimeout(HWND_BROADCAST, WM_SETTINGCHANGE, "Environment")
   广播环境变量变更
```

### 5.3 文件夹选择对话框

```
CoInitializeEx(COINIT_APARTMENTTHREADED)
BROWSEINFOW{
    ulFlags = BIF_RETURNONLYFSDIRS | BIF_NEWDIALOGSTYLE | BIF_EDITBOX,
    lpfn    = BrowseCallback,          // BFFM_INITIALIZED 时设置默认路径
    lParam  = defaultPath,
}
pidl = SHBrowseForFolderW(&bi)
SHGetPathFromIDListW(pidl, buf) → 路径
CoTaskMemFree(pidl); CoUninitialize()
```

### 5.4 PATH 配置（注册表直读写）

不经过 `setx`（有 1024 字符截断风险），直接操作注册表：

```
读: RegOpenKeyExW(HKCU, "Environment") → RegQueryValueExW("PATH")
写: 追加/过滤后 RegSetValueExW("PATH", REG_SZ)
```

- **追加前查重**：逐条拆分 `;`，规范化（小写、去尾部 `\`）后比较
- **卸载时移除**：同样的规范化比较过滤，只移除精确匹配的安装目录

### 5.5 卸载信息注册表项

```
HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\flash_notify
  DisplayName      = "Flash Notify"          (REG_SZ)
  DisplayVersion   = "1.0.0"                 (REG_SZ)
  Publisher        = "flash_notify"          (REG_SZ)
  InstallLocation  = <安装目录>               (REG_SZ)
  UninstallString  = <安装目录>\uninstall.exe (REG_SZ)
  NoModify         = 1                       (REG_DWORD)
  NoRepair         = 1                       (REG_DWORD)
```

注册后出现在「设置 → 应用 → 已安装的应用」列表中。

### 5.6 卸载流程

```
1. 读注册表 InstallLocation（定位安装目录）
2. 删除 flash_notify.exe / uninstall.exe
3. PATH 中过滤移除安装目录
4. RegDeleteKeyExW 删除卸载注册表项
5. 目录为空则删除目录
6. 广播 WM_SETTINGCHANGE
```

---

## 6. 项目结构

```
flash_notify/
├── main.go                  # 主程序（全部 Win32 逻辑，单文件）
├── go.mod                   # module flash_notify
├── rsrc.syso                # 图标资源（rsrc 生成，勿手动编辑）
├── build.bat                # 一键编译（图标→主程序→setup）
├── flash_notify.exe         # 产物：主程序
├── setup.exe                # 产物：安装程序（分发用）
│
├── setup/                   # 安装程序（独立 module）
│   ├── main.go              # 安装/卸载逻辑
│   ├── go.mod               # module flash_notify_setup
│   ├── flash_notify.exe     # 被 embed 的主程序副本（build.bat 自动同步）
│   └── rsrc.syso            # setup 自身图标资源
│
├── assets/                  # 图标资产
│   ├── generate_icons.py    # 图标生成器（SDF 渲染）
│   ├── icon_*.ico           # 各方案图标（c_bolt 为当前使用）
│   └── preview.png          # 方案对比预览图
│
├── scripts/                 # 手动安装脚本（备选方案）
│   ├── install.bat / install.ps1
│   └── uninstall.bat / uninstall.ps1
│
└── docs/
    └── design.md            # 本文档
```

---

## 7. 构建与发布

### 一键构建

```batch
build.bat
```

流程：rsrc 生成图标资源 → 编译主程序 → 同步到 setup 目录 → 编译 setup → 输出到根目录。

### 手动分步构建

```bash
# 图标资源（仅图标变更时需要）
rsrc -ico assets/icon_c_bolt.ico -o rsrc.syso
rsrc -ico assets/icon_c_bolt.ico -o setup/rsrc.syso

# 主程序
go build -ldflags="-s -w" -o flash_notify.exe

# 安装程序（需先同步主程序副本）
cp flash_notify.exe setup/flash_notify.exe
cd setup && go build -ldflags="-s -w" -o setup.exe
```

### 图标变更流程

```bash
# 修改 assets/generate_icons.py 中的配色/样式常量后：
python assets/generate_icons.py
build.bat
```

### 产物体积

| 文件 | 大小 | 说明 |
|------|------|------|
| flash_notify.exe | ~1.7 MB | 主程序（含图标） |
| setup.exe | ~3.7 MB | 安装程序（含图标 + 内嵌主程序） |

### 发布

只需分发 `setup.exe` 单文件。用户双击 → 选目录 → 完成。

---

## 8. 使用说明

```
flash_notify <颜色>

flash_notify #55bd58     绿色
flash_notify #FF0000     红色
flash_notify FF8800      橙色（可省略 #）
flash_notify 0x0000FF    蓝色（0x 前缀）
```

---

## 9. 已知坑与注意事项

### 9.1 分层窗口三要素（务必同时满足）

| 要素 | 错误后果 |
|------|----------|
| DIB 必须 top-down（`BiHeight < 0`） | 全屏显示颜色，无边框效果 |
| 像素必须预乘 alpha | 全屏显示颜色，无边框效果 |
| UpdateLayeredWindow 后立即 hide | 窗口提前可见，时序错乱 |

### 9.2 稳定性加固（v1.1）

针对实际运行中出现的"卡死"问题（绿色边框常亮 + 终端无响应）实施：

**① 根因：goroutine 跨线程迁移导致 Win32 死锁（最关键）**

Go 的 goroutine 会被调度器迁移到不同 OS 线程，而 Win32 窗口与创建它的线程绑定。
跨线程调用 `SetWindowPos`/`DestroyWindow` 等会向窗口线程同步发消息，
若窗口线程无消息循环处理 → 永久阻塞（卡死）。

```go
func runFlash(r, g, b byte) {
    runtime.LockOSThread() // ★ 所有窗口操作锁定在同一 OS 线程
    ...
}
```

**② 看门狗超时强制退出**

主流程在 goroutine 中运行，超时 5s 未完成则 `os.Exit(1)` 强制退出，
保证进程绝不永久卡住、终端不被占用。超时时写入 `%TEMP%\flash_notify_crash.log`
（含当前阶段），便于排查。

**③ 启动时清理残留实例（自愈）**

```go
FindWindow("FlashNotifyWindow") → GetWindowThreadProcessId → TerminateProcess
```

上次卡死的进程残留的窗口，下次执行时自动发现并终止，"后续命令无反应"可自愈。

**④ hide() 双保险**

`ShowWindow(SW_HIDE)` + `SetWindowPos(SWP_HIDEWINDOW)` 同时调用，
确保闪烁"灭"状态真实生效（分层窗口对 ShowWindow 响应不可靠）。

**⑤ 消息泵**

闪烁循环中 `PeekMessage/TranslateMessage/DispatchMessage` 处理挂起消息，
保持窗口响应，避免消息堆积引发系统行为异常。

### 9.3 其他

- **DPI**：启动时 `SetProcessDPIAware()`，保证高缩放下使用物理像素
- **资源体积**：4K 显示器单窗口 DIB 约 32MB，多屏注意及时释放
- **安全性**：`WS_EX_TRANSPARENT` 保证不拦截鼠标键盘；进程即用即走，无驻留
- **setx 限制**：PATH 操作一律走注册表，避免 1024 字符截断
- **Go 回调**：`syscall.NewCallback` 用于 EnumDisplayMonitors / SHBrowseForFolder 回调

---

## 10. 附录

### A. Win32 API 清单

**主程序（user32/gdi32/kernel32）**

| API | 用途 |
|-----|------|
| `CreateWindowExW` / `DestroyWindow` | 窗口生命周期 |
| `ShowWindow` / `SetWindowPos` | 显示/隐藏控制 |
| `UpdateLayeredWindow` | 分层窗口内容（per-pixel alpha） |
| `EnumDisplayMonitors` / `GetMonitorInfoW` | 显示器枚举 |
| `RegisterClassExW` / `DefWindowProcW` | 窗口类 |
| `GetDC` / `ReleaseDC` | 设备上下文 |
| `CreateCompatibleDC` / `DeleteDC` | 内存 DC |
| `CreateDIBSection` / `SelectObject` / `DeleteObject` | 位图 |
| `GetSystemMetrics` / `SetProcessDPIAware` | 系统信息 / DPI |
| `GetModuleHandleW` | 实例句柄 |

**安装程序（shell32/ole32/advapi32/user32）**

| API | 用途 |
|-----|------|
| `SHBrowseForFolderW` / `SHGetPathFromIDListW` | 目录选择对话框 |
| `CoInitializeEx` / `CoUninitialize` / `CoTaskMemFree` | COM 生命周期 |
| `RegCreateKeyExW` / `RegOpenKeyExW` / `RegCloseKey` | 注册表键 |
| `RegSetValueExW` / `RegQueryValueExW` | 注册表值读写 |
| `RegDeleteKeyExW` / `RegDeleteValueW` | 注册表删除 |
| `SendMessageTimeoutW` | 广播 WM_SETTINGCHANGE |

### B. 关键常量

| 常量 | 值 | 说明 |
|------|-----|------|
| `WS_EX_LAYERED` | 0x00080000 | 分层窗口 |
| `WS_EX_TRANSPARENT` | 0x00000020 | 鼠标穿透 |
| `WS_EX_TOPMOST` | 0x00000008 | 置顶 |
| `WS_EX_TOOLWINDOW` | 0x00000080 | 不在任务栏显示 |
| `WS_EX_NOACTIVATE` | 0x08000000 | 不激活 |
| `ULW_ALPHA` | 0x00000002 | per-pixel alpha 模式 |
| `AC_SRC_ALPHA` | 1 | 源位图含 alpha（需预乘） |
| `BIF_RETURNONLYFSDIRS` | 0x00000001 | 仅文件夹 |
| `BIF_NEWDIALOGSTYLE` | 0x00000040 | 新式对话框（可调大小） |
| `BFFM_SETSELECTIONW` | 0x0467 | 设置初始选中路径 |
| `WM_SETTINGCHANGE` | 0x001A | 环境变量变更广播 |
| `REG_SZ` / `REG_DWORD` | 1 / 4 | 注册表值类型 |
| `HKEY_CURRENT_USER` | 0x80000001 | HKCU |

### C. 版本历史（视觉/参数演进）

| 变更 | 最终值 |
|------|--------|
| 边框宽度 50 → 30 → 20 → **15 px** | 15 |
| 闪烁次数 3 → 5 → 4 → **3 次** | 3 |
| 亮/灭时长 100/100 → 150/100 → **110/110 ms** | 110/110 |
| 渐变曲线 线性 → 分段阶梯 → 线性 → **前50%实色+后50%线性** | 组合曲线 |
| 图标 无 → 绿边框闪电 → **紫边框+暗金闪电** | C 方案 |
