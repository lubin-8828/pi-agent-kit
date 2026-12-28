// flash_notify - Windows 屏幕边框闪烁通知工具
//
// 用法: flash_notify #RRGGBB
// 示例: flash_notify #55bd58
//
// 在所有显示器屏幕四周显示 50px 宽的渐变闪烁边框，
// 闪烁 3 次，每次 100ms，间隔 100ms。

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// ============================================================================
// Win32 常量
// ============================================================================

const (
	// 窗口扩展样式
	WS_EX_LAYERED    = 0x00080000 // 分层窗口
	WS_EX_TRANSPARENT = 0x00000020 // 鼠标点击穿透
	WS_EX_TOPMOST     = 0x00000008 // 置顶
	WS_EX_TOOLWINDOW  = 0x00000080 // 不在任务栏显示
	WS_EX_NOACTIVATE  = 0x08000000 // 不激活

	// 窗口样式
	WS_POPUP = 0x80000000 // 无边框弹出窗口

	// 窗口类样式
	CS_HREDRAW = 0x0002
	CS_VREDRAW = 0x0001

	// ShowWindow 命令
	SW_HIDE = 0
	SW_SHOW = 5

	// SetWindowPos 常量
	HWND_TOPMOST   = ^uintptr(0) // -1
	SWP_NOACTIVATE = 0x0010
	SWP_NOMOVE     = 0x0002
	SWP_NOSIZE     = 0x0001
	SWP_SHOWWINDOW = 0x0040
	SWP_HIDEWINDOW = 0x0080

	// PeekMessage 常量
	PM_REMOVE = 0x0001

	// 进程访问权限
	PROCESS_TERMINATE = 0x0001

	// 看门狗超时（正常流程 <1s，此处给足余量）
	WATCHDOG_TIMEOUT = 5 * time.Second

	// UpdateLayeredWindow 标志
	ULW_ALPHA = 0x00000002

	// 混合函数常量
	AC_SRC_OVER  = 0
	AC_SRC_ALPHA = 1

	// 位图常量
	BI_RGB       = 0
	DIB_RGB_COLORS = 0

	// 系统指标
	SM_XVIRTUALSCREEN  = 76
	SM_YVIRTUALSCREEN  = 77
	SM_CXVIRTUALSCREEN = 78
	SM_CYVIRTUALSCREEN = 79

	// 闪烁参数
	BORDER_WIDTH = 15 // 边框宽度（像素）
	FLASH_COUNT  = 3  // 闪烁次数
	FLASH_ON_MS  = 110 // 每次亮的时长（毫秒）
	FLASH_OFF_MS = 110 // 每次灭的时长（毫秒）
)

// ============================================================================
// Win32 结构体
// ============================================================================

type POINT struct {
	X int32
	Y int32
}

type SIZE struct {
	CX int32
	CY int32
}

type RECT struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

func (r RECT) Width() int32  { return r.Right - r.Left }
func (r RECT) Height() int32 { return r.Bottom - r.Top }

type BLENDFUNCTION struct {
	BlendOp             byte
	BlendFlags          byte
	SourceConstantAlpha byte
	AlphaFormat         byte
}

type BITMAPINFOHEADER struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32 // 正值 = bottom-up (原点在左下角)
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

type BITMAPINFO struct {
	BmiHeader BITMAPINFOHEADER
}

type MONITORINFOEX struct {
	CbSize    uint32
	RcMonitor RECT
	RcWork    RECT
	DwFlags   uint32
	SzDevice  [32]uint16 // CCHDEVICENAME = 32
}

type WNDCLASSEX struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     syscall.Handle
	HIcon         syscall.Handle
	HCursor       syscall.Handle
	HbrBackground syscall.Handle
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       syscall.Handle
}

type MSG struct {
	Hwnd    syscall.Handle
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      POINT
}

// ============================================================================
// 应用数据结构
// ============================================================================

// MonitorInfo 显示器信息
type MonitorInfo struct {
	Rect RECT // 显示器在虚拟屏幕坐标系中的矩形
}

// FlashWindow 单个显示器的闪烁窗口
type FlashWindow struct {
	Hwnd     syscall.Handle    // 窗口句柄
	HdcMem   syscall.Handle    // 内存 DC
	HBitmap  syscall.Handle    // 渐变位图
	Pixels   unsafe.Pointer    // 位图像素数据指针
	Width    int32             // 位图宽度
	Height   int32             // 位图高度
}

// ============================================================================
// Win32 DLL 函数
// ============================================================================

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	// user32.dll
	procCreateWindowEx       = user32.NewProc("CreateWindowExW")
	procDefWindowProc        = user32.NewProc("DefWindowProcW")
	procDestroyWindow        = user32.NewProc("DestroyWindow")
	procShowWindow           = user32.NewProc("ShowWindow")
	procUpdateLayeredWindow  = user32.NewProc("UpdateLayeredWindow")
	procSetWindowPos         = user32.NewProc("SetWindowPos")
	procEnumDisplayMonitors  = user32.NewProc("EnumDisplayMonitors")
	procGetMonitorInfo       = user32.NewProc("GetMonitorInfoW")
	procRegisterClassEx      = user32.NewProc("RegisterClassExW")
	procGetDC                = user32.NewProc("GetDC")
	procReleaseDC            = user32.NewProc("ReleaseDC")
	procGetSystemMetrics     = user32.NewProc("GetSystemMetrics")
	procSetProcessDPIAware   = user32.NewProc("SetProcessDPIAware")
	procFindWindow           = user32.NewProc("FindWindowW")
	procGetWindowThreadPid   = user32.NewProc("GetWindowThreadProcessId")
	procPeekMessage          = user32.NewProc("PeekMessageW")
	procTranslateMessage     = user32.NewProc("TranslateMessage")
	procDispatchMessage      = user32.NewProc("DispatchMessageW")

	// gdi32.dll
	procCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	procDeleteDC           = gdi32.NewProc("DeleteDC")
	procCreateDIBSection   = gdi32.NewProc("CreateDIBSection")
	procSelectObject       = gdi32.NewProc("SelectObject")
	procDeleteObject       = gdi32.NewProc("DeleteObject")

	// kernel32.dll
	procGetModuleHandle = kernel32.NewProc("GetModuleHandleW")
	procOpenProcess     = kernel32.NewProc("OpenProcess")
	procTerminateProcess = kernel32.NewProc("TerminateProcess")
	procCloseHandle     = kernel32.NewProc("CloseHandle")
)

// ============================================================================
// 全局变量（用于显示器枚举回调）
// ============================================================================

var gMonitors []MonitorInfo

// ============================================================================
// Win32 辅助函数
// ============================================================================

func _CreateWindowEx(dwExStyle uint32, className, windowName *uint16,
	dwStyle uint32, x, y, w, h int32, hWndParent syscall.Handle,
	hMenu syscall.Handle, hInstance syscall.Handle, lpParam unsafe.Pointer) syscall.Handle {

	ret, _, _ := syscall.SyscallN(procCreateWindowEx.Addr(),
		uintptr(dwExStyle),
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(windowName)),
		uintptr(dwStyle),
		uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		uintptr(hWndParent), uintptr(hMenu), uintptr(hInstance),
		uintptr(lpParam),
	)
	return syscall.Handle(ret)
}

func _ShowWindow(hwnd syscall.Handle, nCmdShow int32) bool {
	ret, _, _ := syscall.SyscallN(procShowWindow.Addr(),
		uintptr(hwnd), uintptr(nCmdShow))
	return ret != 0
}

func _UpdateLayeredWindow(hwnd, hdcDst syscall.Handle, pptDst *POINT,
	psize *SIZE, hdcSrc syscall.Handle, pptSrc *POINT, crKey uint32,
	pblend *BLENDFUNCTION, dwFlags uint32) bool {

	ret, _, _ := syscall.SyscallN(procUpdateLayeredWindow.Addr(),
		uintptr(hwnd), uintptr(hdcDst),
		uintptr(unsafe.Pointer(pptDst)),
		uintptr(unsafe.Pointer(psize)),
		uintptr(hdcSrc),
		uintptr(unsafe.Pointer(pptSrc)),
		uintptr(crKey),
		uintptr(unsafe.Pointer(pblend)),
		uintptr(dwFlags),
	)
	return ret != 0
}

func _DestroyWindow(hwnd syscall.Handle) bool {
	ret, _, _ := syscall.SyscallN(procDestroyWindow.Addr(), uintptr(hwnd))
	return ret != 0
}

func _GetDC(hwnd syscall.Handle) syscall.Handle {
	ret, _, _ := syscall.SyscallN(procGetDC.Addr(), uintptr(hwnd))
	return syscall.Handle(ret)
}

func _ReleaseDC(hwnd, hdc syscall.Handle) bool {
	ret, _, _ := syscall.SyscallN(procReleaseDC.Addr(), uintptr(hwnd), uintptr(hdc))
	return ret != 0
}

func _CreateCompatibleDC(hdc syscall.Handle) syscall.Handle {
	ret, _, _ := syscall.SyscallN(procCreateCompatibleDC.Addr(), uintptr(hdc))
	return syscall.Handle(ret)
}

func _DeleteDC(hdc syscall.Handle) bool {
	ret, _, _ := syscall.SyscallN(procDeleteDC.Addr(), uintptr(hdc))
	return ret != 0
}

func _CreateDIBSection(hdc syscall.Handle, pbmi *BITMAPINFO, usage uint,
	ppvBits *unsafe.Pointer, hSection syscall.Handle, offset uint32) syscall.Handle {

	ret, _, _ := syscall.SyscallN(procCreateDIBSection.Addr(),
		uintptr(hdc),
		uintptr(unsafe.Pointer(pbmi)),
		uintptr(usage),
		uintptr(unsafe.Pointer(ppvBits)),
		uintptr(hSection),
		uintptr(offset),
	)
	return syscall.Handle(ret)
}

func _SelectObject(hdc, hObj syscall.Handle) syscall.Handle {
	ret, _, _ := syscall.SyscallN(procSelectObject.Addr(), uintptr(hdc), uintptr(hObj))
	return syscall.Handle(ret)
}

func _DeleteObject(hObj syscall.Handle) bool {
	ret, _, _ := syscall.SyscallN(procDeleteObject.Addr(), uintptr(hObj))
	return ret != 0
}

func _GetSystemMetrics(nIndex int32) int32 {
	ret, _, _ := syscall.SyscallN(procGetSystemMetrics.Addr(), uintptr(nIndex))
	return int32(ret)
}

func _SetProcessDPIAware() bool {
	ret, _, _ := syscall.SyscallN(procSetProcessDPIAware.Addr())
	return ret != 0
}

func _GetMonitorInfo(hMonitor syscall.Handle, lpmi *MONITORINFOEX) bool {
	ret, _, _ := syscall.SyscallN(procGetMonitorInfo.Addr(),
		uintptr(hMonitor),
		uintptr(unsafe.Pointer(lpmi)),
	)
	return ret != 0
}

func _RegisterClassEx(wc *WNDCLASSEX) uint16 {
	ret, _, _ := syscall.SyscallN(procRegisterClassEx.Addr(),
		uintptr(unsafe.Pointer(wc)))
	return uint16(ret)
}

func _FindWindow(className *uint16) syscall.Handle {
	ret, _, _ := syscall.SyscallN(procFindWindow.Addr(),
		uintptr(unsafe.Pointer(className)),
		0)
	return syscall.Handle(ret)
}

func _GetWindowThreadProcessId(hwnd syscall.Handle, pid *uint32) uint32 {
	ret, _, _ := syscall.SyscallN(procGetWindowThreadPid.Addr(),
		uintptr(hwnd),
		uintptr(unsafe.Pointer(pid)))
	return uint32(ret)
}

func _OpenProcess(desiredAccess uint32, inheritHandle bool, pid uint32) syscall.Handle {
	inherit := uintptr(0)
	if inheritHandle {
		inherit = 1
	}
	ret, _, _ := syscall.SyscallN(procOpenProcess.Addr(),
		uintptr(desiredAccess),
		inherit,
		uintptr(pid))
	return syscall.Handle(ret)
}

func _TerminateProcess(hProc syscall.Handle, exitCode uint32) bool {
	ret, _, _ := syscall.SyscallN(procTerminateProcess.Addr(),
		uintptr(hProc),
		uintptr(exitCode))
	return ret != 0
}

func _CloseHandle(hObj syscall.Handle) bool {
	ret, _, _ := syscall.SyscallN(procCloseHandle.Addr(),
		uintptr(hObj))
	return ret != 0
}

// ============================================================================
// 加固：消息泵、阶段标记、残留清理、看门狗日志
// ============================================================================

// pumpMessages 处理窗口挂起的消息，保持窗口响应
// （分层窗口虽无需 WM_PAINT，但及时处理消息可避免系统行为异常）
func pumpMessages() {
	var msg MSG
	for {
		ret, _, _ := syscall.SyscallN(procPeekMessage.Addr(),
			uintptr(unsafe.Pointer(&msg)),
			0, 0, 0,
			uintptr(PM_REMOVE))
		if ret == 0 {
			break
		}
		syscall.SyscallN(procTranslateMessage.Addr(),
			uintptr(unsafe.Pointer(&msg)))
		syscall.SyscallN(procDispatchMessage.Addr(),
			uintptr(unsafe.Pointer(&msg)))
	}
}

// 当前执行阶段（看门狗超时时用于记录卡住位置）
var currentStage atomic.Value // string

func setStage(s string) {
	currentStage.Store(s)
}

func getStage() string {
	v := currentStage.Load()
	if v == nil {
		return ""
	}
	return v.(string)
}

// writeCrashLog 记录异常日志，便于排查
func writeCrashLog(reason string) {
	logPath := filepath.Join(os.TempDir(), "flash_notify_crash.log")
	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s [pid=%d] %s (stage=%s)\n",
		time.Now().Format(time.RFC3339), os.Getpid(), reason, getStage())
}

// cleanupStaleInstances 清理残留的卡死实例：
// 找到类名 FlashNotifyWindow 的窗口，终止其所属进程。
// 这样即使上次运行异常退出，下次启动也能自愈。
func cleanupStaleInstances() {
	className, err := syscall.UTF16PtrFromString("FlashNotifyWindow")
	if err != nil {
		return
	}

	hwnd := _FindWindow(className)
	if hwnd == 0 {
		return // 无残留窗口
	}

	var pid uint32
	_GetWindowThreadProcessId(hwnd, &pid)
	if pid == 0 || pid == uint32(os.Getpid()) {
		return
	}

	hProc := _OpenProcess(PROCESS_TERMINATE, false, pid)
	if hProc == 0 {
		return // 无权限或进程已退出
	}
	_TerminateProcess(hProc, 1)
	_CloseHandle(hProc)
	// 等待进程退出，避免窗口类/资源冲突
	time.Sleep(100 * time.Millisecond)
}

// ============================================================================
// 显示器枚举回调
// ============================================================================

func monitorEnumProc(hMonitor syscall.Handle, hdc syscall.Handle,
	lprcMonitor *RECT, dwData uintptr) uintptr {

	var mi MONITORINFOEX
	mi.CbSize = uint32(unsafe.Sizeof(mi))

	if !_GetMonitorInfo(hMonitor, &mi) {
		return 1 // 跳过获取失败的显示器，继续枚举
	}

	gMonitors = append(gMonitors, MonitorInfo{
		Rect: mi.RcMonitor,
	})
	return 1 // TRUE = 继续枚举
}

// ============================================================================
// 显示器枚举
// ============================================================================

func enumMonitors() ([]MonitorInfo, error) {
	gMonitors = nil

	callback := syscall.NewCallback(monitorEnumProc)

	ret, _, _ := syscall.SyscallN(procEnumDisplayMonitors.Addr(),
		uintptr(0), // hdc = NULL
		uintptr(0), // lprcClip = NULL
		callback,
		uintptr(0), // dwData
	)

	if ret == 0 {
		// 枚举失败时的降级方案：使用主显示器
		return fallbackMonitor(), nil
	}

	if len(gMonitors) == 0 {
		return fallbackMonitor(), nil
	}

	return gMonitors, nil
}

// fallbackMonitor 降级方案：使用虚拟屏幕尺寸
func fallbackMonitor() []MonitorInfo {
	x := _GetSystemMetrics(SM_XVIRTUALSCREEN)
	y := _GetSystemMetrics(SM_YVIRTUALSCREEN)
	w := _GetSystemMetrics(SM_CXVIRTUALSCREEN)
	h := _GetSystemMetrics(SM_CYVIRTUALSCREEN)

	if w <= 0 || h <= 0 {
		// 最后的降级：使用 GetDC(NULL) + GetDeviceCaps 可以获取主显示器信息
		// 这里简单使用 1920x1080
		return []MonitorInfo{{
			Rect: RECT{Left: 0, Top: 0, Right: 1920, Bottom: 1080},
		}}
	}

	return []MonitorInfo{{
		Rect: RECT{Left: x, Top: y, Right: x + w, Bottom: y + h},
	}}
}

// ============================================================================
// 窗口类注册
// ============================================================================

func registerWindowClass(hInstance syscall.Handle, className string) error {
	namePtr, err := syscall.UTF16PtrFromString(className)
	if err != nil {
		return fmt.Errorf("UTF16编码失败: %w", err)
	}

	wc := WNDCLASSEX{
		CbSize:        uint32(unsafe.Sizeof(WNDCLASSEX{})),
		Style:         CS_HREDRAW | CS_VREDRAW,
		LpfnWndProc:   procDefWindowProc.Addr(),
		HInstance:     hInstance,
		HCursor:       0,
		HbrBackground: 0,
		LpszClassName: namePtr,
	}

	atom := _RegisterClassEx(&wc)
	if atom == 0 {
		// 如果已注册（ERROR_CLASS_ALREADY_EXISTS），忽略
		// 实际上 RegisterClassEx 在这种情况下也会返回 0
		// 我们简单地忽略错误，因为重复注册不影响使用
	}
	return nil
}

// ============================================================================
// 创建闪烁窗口
// ============================================================================

func newFlashWindow(monitor MonitorInfo, r, g, b byte) (*FlashWindow, error) {
	width := monitor.Rect.Width()
	height := monitor.Rect.Height()

	// 注册窗口类
	className := "FlashNotifyWindow"
	classNamePtr, err := syscall.UTF16PtrFromString(className)
	if err != nil {
		return nil, fmt.Errorf("UTF16编码失败: %w", err)
	}

	hInstance, _, _ := syscall.SyscallN(procGetModuleHandle.Addr(), 0)
	registerWindowClass(syscall.Handle(hInstance), className)

	// 创建分层窗口（先用 0 尺寸，稍后 UpdateLayeredWindow 设置实际尺寸）
	hwnd := _CreateWindowEx(
		WS_EX_LAYERED|WS_EX_TRANSPARENT|WS_EX_TOPMOST|WS_EX_TOOLWINDOW|WS_EX_NOACTIVATE,
		classNamePtr,
		nil, // 无标题
		WS_POPUP,
		monitor.Rect.Left, monitor.Rect.Top,
		width, height,
		0, 0, syscall.Handle(hInstance), nil,
	)

	if hwnd == 0 {
		return nil, fmt.Errorf("CreateWindowEx 失败")
	}

	// 创建渐变位图
	hbm, pixels, err := buildGradientBitmap(width, height, r, g, b)
	if err != nil {
		_DestroyWindow(hwnd)
		return nil, err
	}

	// 创建内存 DC 并选入位图
	hdcScreen := _GetDC(0)
	hdcMem := _CreateCompatibleDC(hdcScreen)
	_ReleaseDC(0, hdcScreen)

	if hdcMem == 0 {
		_DeleteObject(hbm)
		_DestroyWindow(hwnd)
		return nil, fmt.Errorf("CreateCompatibleDC 失败")
	}

	oldBmp := _SelectObject(hdcMem, hbm)

	// 使用 UpdateLayeredWindow 设置窗口内容
	var dstPos POINT
	var winSize SIZE
	// 对于 bottom-up 位图（BiHeight > 0），不需要额外偏移
	// 但 UpdateLayeredWindow 使用 top-down 坐标，所以这里正常设置
	dstPos = POINT{X: monitor.Rect.Left, Y: monitor.Rect.Top}
	winSize = SIZE{CX: width, CY: height}
	srcPos := POINT{X: 0, Y: 0}
	blend := BLENDFUNCTION{
		BlendOp:             AC_SRC_OVER,
		BlendFlags:          0,
		SourceConstantAlpha: 255,
		AlphaFormat:         AC_SRC_ALPHA,
	}

	if !_UpdateLayeredWindow(hwnd, 0, &dstPos, &winSize, hdcMem, &srcPos, 0, &blend, ULW_ALPHA) {
		_SelectObject(hdcMem, oldBmp)
		_DeleteObject(hbm)
		_DeleteDC(hdcMem)
		_DestroyWindow(hwnd)
		return nil, fmt.Errorf("UpdateLayeredWindow 失败")
	}

	fw := &FlashWindow{
		Hwnd:    hwnd,
		HdcMem:  hdcMem,
		HBitmap: hbm,
		Pixels:  pixels,
		Width:   width,
		Height:  height,
	}

	// UpdateLayeredWindow 会让窗口自动可见，立即隐藏
	fw.hide()

	return fw, nil
}

// ============================================================================
// 渐变边框位图生成
// ============================================================================

func buildGradientBitmap(width, height int32, r, g, b byte) (syscall.Handle, unsafe.Pointer, error) {
	// 创建 BITMAPINFO
	// 关键: BiHeight 必须为负值 = top-down DIB
	// UpdateLayeredWindow 要求 top-down 位图
	bih := BITMAPINFOHEADER{
		BiSize:        uint32(unsafe.Sizeof(BITMAPINFOHEADER{})),
		BiWidth:       width,
		BiHeight:      -height, // 负值 = top-down (原点在左上角)
		BiPlanes:      1,
		BiBitCount:    32,
		BiCompression: BI_RGB,
	}
	bmi := BITMAPINFO{BmiHeader: bih}

	// 获取屏幕 DC
	hdcScreen := _GetDC(0)
	defer _ReleaseDC(0, hdcScreen)

	// 创建 DIB Section
	var pBits unsafe.Pointer
	hBitmap := _CreateDIBSection(hdcScreen, &bmi, DIB_RGB_COLORS, &pBits, 0, 0)
	if hBitmap == 0 {
		return 0, nil, fmt.Errorf("CreateDIBSection 失败")
	}

	// 填充像素数据
	// 32-bit BGRA, top-down: 第 0 行 = 屏幕顶部 (y=0)
	pixelCount := int(width) * int(height)
	pixels := unsafe.Slice((*uint32)(pBits), pixelCount)

	borderW := int32(BORDER_WIDTH)

	for screenY := int32(0); screenY < height; screenY++ {
		for screenX := int32(0); screenX < width; screenX++ {
			// 计算到四条边缘的最短距离
			distTop := screenY
			distBottom := height - 1 - screenY
			distLeft := screenX
			distRight := width - 1 - screenX

			minDist := distTop
			if distBottom < minDist {
				minDist = distBottom
			}
			if distLeft < minDist {
				minDist = distLeft
			}
			if distRight < minDist {
				minDist = distRight
			}

			var alpha byte
			if minDist < borderW {
				// 前 50% 宽度完全不透明，后 50% 线性渐隐到透明
				t := float64(minDist) / float64(borderW)
				af := 2.0 * (1.0 - t)
				if af > 1.0 {
					af = 1.0
				}
				alpha = byte(af * 255)
			} else {
				alpha = 0
			}

			// top-down: screenY 直接对应位图行
			bitmapRow := int(screenY)
			idx := bitmapRow*int(width) + int(screenX)

			// BGRA 格式 + 预乘 alpha (AC_SRC_ALPHA 要求预乘)
			// premul = original * alpha / 255
			a := uint32(alpha)
			premulB := byte(uint32(b) * a / 255)
			premulG := byte(uint32(g) * a / 255)
			premulR := byte(uint32(r) * a / 255)

			pixels[idx] = uint32(premulB) | (uint32(premulG) << 8) | (uint32(premulR) << 16) | (a << 24)
		}
	}

	return hBitmap, pBits, nil
}

// ============================================================================
// 窗口显示/隐藏控制
// ============================================================================

func (fw *FlashWindow) show() {
	// 双保险：ShowWindow + SetWindowPos 置顶显示
	// （分层窗口对 ShowWindow 的响应不稳定，两者同时调用确保生效）
	_ShowWindow(fw.Hwnd, SW_SHOW)
	syscall.SyscallN(procSetWindowPos.Addr(),
		uintptr(fw.Hwnd),
		HWND_TOPMOST,
		uintptr(0), uintptr(0), uintptr(0), uintptr(0),
		uintptr(SWP_NOACTIVATE|SWP_NOMOVE|SWP_NOSIZE|SWP_SHOWWINDOW),
	)
}

func (fw *FlashWindow) hide() {
	// 双保险：ShowWindow + SetWindowPos 隐藏
	// SWP_HIDEWINDOW 对分层窗口更可靠，确保闪烁的"灭"状态真实生效
	_ShowWindow(fw.Hwnd, SW_HIDE)
	syscall.SyscallN(procSetWindowPos.Addr(),
		uintptr(fw.Hwnd),
		0,
		uintptr(0), uintptr(0), uintptr(0), uintptr(0),
		uintptr(SWP_NOACTIVATE|SWP_NOMOVE|SWP_NOSIZE|SWP_HIDEWINDOW),
	)
}

func (fw *FlashWindow) close() {
	// 防御性清理：先销毁窗口，再释放 GDI 资源；
	// 句柄置 0 防止重复清理
	if fw.Hwnd != 0 {
		_DestroyWindow(fw.Hwnd)
		fw.Hwnd = 0
	}
	if fw.HdcMem != 0 {
		_DeleteDC(fw.HdcMem)
		fw.HdcMem = 0
	}
	if fw.HBitmap != 0 {
		_DeleteObject(fw.HBitmap)
		fw.HBitmap = 0
	}
}

// ============================================================================
// 颜色解析
// ============================================================================

// parseColor 解析颜色字符串，支持格式:
//
//	#RRGGBB  (如 #55bd58)
//	RRGGBB   (如 55bd58)
//	0xRRGGBB (如 0x55bd58)
func parseColor(s string) (r, g, b byte, err error) {
	// 去除空白
	s = strings.TrimSpace(s)

	// 去除前缀
	s = strings.TrimPrefix(s, "#")
	s = strings.TrimPrefix(s, "0x")
	s = strings.TrimPrefix(s, "0X")

	if len(s) != 6 {
		return 0, 0, 0, fmt.Errorf("无效的颜色格式: 需要 6 位十六进制值 (如 #55bd58)")
	}

	val, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("无效的十六进制颜色值: %s", s)
	}

	r = byte((val >> 16) & 0xFF)
	g = byte((val >> 8) & 0xFF)
	b = byte(val & 0xFF)

	return r, g, b, nil
}

// ============================================================================
// 主函数
// ============================================================================

func main() {
	// 解析命令行参数
	if len(os.Args) < 2 {
		fmt.Println("flash_notify - Windows 屏幕边框闪烁通知工具")
		fmt.Println()
		fmt.Println("用法: flash_notify <颜色>")
		fmt.Println()
		fmt.Println("示例:")
		fmt.Println("  flash_notify #55bd58   绿色闪烁")
		fmt.Println("  flash_notify #FF0000   红色闪烁")
		fmt.Println("  flash_notify #0000FF   蓝色闪烁")
		fmt.Println("  flash_notify FF8800    橙色闪烁")
		fmt.Println()
		fmt.Println("颜色格式: 6位十六进制 RRGGBB，支持 # 或 0x 前缀")
		os.Exit(1)
	}

	r, g, b, err := parseColor(os.Args[1])
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		os.Exit(2)
	}

	// 清理残留的卡死实例（自愈：保证后续命令始终有响应）
	cleanupStaleInstances()

	// 看门狗：主流程在独立 goroutine 中运行，
	// 若超过 WATCHDOG_TIMEOUT 未完成（某个 Win32 调用异常阻塞），
	// 强制退出进程，保证绝不永久卡住、终端不被占用。
	done := make(chan struct{})
	go func() {
		defer func() {
			if r := recover(); r != nil {
				writeCrashLog(fmt.Sprintf("panic: %v", r))
			}
			close(done)
		}()
		runFlash(r, g, b)
	}()

	select {
	case <-done:
		// 正常完成
	case <-time.After(WATCHDOG_TIMEOUT):
		writeCrashLog("看门狗超时强制退出")
		os.Exit(1)
	}
}

// runFlash 闪烁主流程。
// ★ 必须调用 runtime.LockOSThread()：
// Win32 窗口与创建它的线程绑定，SetWindowPos/DestroyWindow 等操作
// 会向窗口线程同步发送消息；若 goroutine 被 Go 调度器迁移到其他线程，
// 而窗口线程没有消息循环处理，就会永久阻塞（卡死）。
// 锁定线程后所有窗口操作保证在同一线程执行，杜绝跨线程死锁。
func runFlash(r, g, b byte) {
	runtime.LockOSThread()

	// 设置 DPI 感知（失败不影响继续）
	_SetProcessDPIAware()

	// 枚举所有显示器
	setStage("enum-monitors")
	monitors, err := enumMonitors()
	if err != nil {
		fmt.Fprintf(os.Stderr, "警告: 枚举显示器失败 (%v)，使用主显示器\n", err)
	}

	// 为每个显示器创建闪烁窗口
	setStage("create-windows")
	var windows []*FlashWindow
	for _, mon := range monitors {
		fw, err := newFlashWindow(mon, r, g, b)
		if err != nil {
			fmt.Fprintf(os.Stderr, "警告: 为显示器创建窗口失败: %v\n", err)
			continue
		}
		windows = append(windows, fw)
	}

	if len(windows) == 0 {
		fmt.Fprintln(os.Stderr, "错误: 无法创建任何闪烁窗口")
		os.Exit(3)
	}

	// 执行闪烁
	// 时序: 亮(110ms) → 灭(110ms) → 亮(110ms) → 灭(110ms) → 亮(110ms)
	for i := 0; i < FLASH_COUNT; i++ {
		// 显示所有窗口
		setStage("flash-on")
		for _, fw := range windows {
			fw.show()
		}
		pumpMessages()

		time.Sleep(time.Duration(FLASH_ON_MS) * time.Millisecond)

		// 隐藏所有窗口
		setStage("flash-off")
		for _, fw := range windows {
			fw.hide()
		}
		pumpMessages()

		// 闪烁间隔（最后一次不需要）
		if i < FLASH_COUNT-1 {
			time.Sleep(time.Duration(FLASH_OFF_MS) * time.Millisecond)
		}
	}

	// 清理资源
	setStage("cleanup")
	for _, fw := range windows {
		fw.close()
	}
}
