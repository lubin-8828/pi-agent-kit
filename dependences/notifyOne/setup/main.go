// flash_notify 安装/卸载程序
//
// 安装: setup.exe          (双击运行，选择目录安装)
// 卸载: setup.exe /u       (或通过 Windows 程序和功能卸载)

package main

import (
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

//go:embed flash_notify.exe
var flashNotifyData []byte

// ============================================================================
// 常量
// ============================================================================

const (
	APP_NAME    = "Flash Notify"
	APP_VERSION = "1.0.0"
	APP_PUBLISHER = "flash_notify"
	EXE_NAME    = "flash_notify.exe"
	UNINST_NAME = "uninstall.exe"
	REG_UNINST  = `Software\Microsoft\Windows\CurrentVersion\Uninstall\flash_notify`

	// COM
	COINIT_APARTMENTTHREADED = 0x2

	// 注册表
	HKEY_CURRENT_USER = 0x80000001
	KEY_WRITE         = 0x00020006
	KEY_READ          = 0x00020019
	KEY_ALL_ACCESS    = 0x000F003F
	REG_SZ            = 1
	REG_EXPAND_SZ     = 2
	REG_DWORD         = 4

	// 广播消息
	HWND_BROADCAST   = 0xFFFF
	WM_SETTINGCHANGE = 0x001A
	SMTO_ABORTIFHUNG = 0x0002

	// 文件夹对话框
	BIF_RETURNONLYFSDIRS = 0x00000001
	BIF_NEWDIALOGSTYLE   = 0x00000040
	BIF_EDITBOX          = 0x00000010
	BFFM_INITIALIZED     = 1
	BFFM_SETSELECTIONW   = 0x0400 + 103
	MAX_PATH             = 260
)

// ============================================================================
// 数据结构
// ============================================================================

type BROWSEINFOW struct {
	HwndOwner      syscall.Handle
	PidlRoot       uintptr
	PszDisplayName *uint16
	LpszTitle      *uint16
	UlFlags        uint32
	Lpfn           uintptr
	LParam         uintptr
	IImage         int32
}

// ============================================================================
// DLL 函数声明
// ============================================================================

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	// ole32
	procCoInitializeEx  = ole32.NewProc("CoInitializeEx")
	procCoUninitialize  = ole32.NewProc("CoUninitialize")
	procCoTaskMemFree   = ole32.NewProc("CoTaskMemFree")

	// shell32
	procSHBrowseForFolder  = shell32.NewProc("SHBrowseForFolderW")
	procSHGetPathFromIDList = shell32.NewProc("SHGetPathFromIDListW")

	// advapi32
	procRegCreateKeyEx  = advapi32.NewProc("RegCreateKeyExW")
	procRegSetValueEx   = advapi32.NewProc("RegSetValueExW")
	procRegOpenKeyEx    = advapi32.NewProc("RegOpenKeyExW")
	procRegQueryValueEx = advapi32.NewProc("RegQueryValueExW")
	procRegDeleteKeyEx  = advapi32.NewProc("RegDeleteKeyExW")
	procRegDeleteValue  = advapi32.NewProc("RegDeleteValueW")
	procRegCloseKey     = advapi32.NewProc("RegCloseKey")

	// user32
	procSendMessageTimeout = user32.NewProc("SendMessageTimeoutW")
	procSetProcessDPIAware = user32.NewProc("SetProcessDPIAware")
)

// ============================================================================
// 辅助函数
// ============================================================================

func showBanner() {
	fmt.Println("==============================================")
	fmt.Println("  Flash Notify - 安装/卸载程序 v" + APP_VERSION)
	fmt.Println("==============================================")
	fmt.Println()
}

func showUsage() {
	fmt.Println("用法:")
	fmt.Println("  setup.exe          安装 flash_notify")
	fmt.Println("  setup.exe /u       卸载 flash_notify")
	fmt.Println("  setup.exe /?       显示帮助")
	fmt.Println()
}

func pressEnter() {
	fmt.Print("按 Enter 键退出...")
	fmt.Scanln()
}

// ============================================================================
// 文件夹选择对话框
// ============================================================================

func browseCallback(hwnd syscall.Handle, uMsg uint32, lParam uintptr, lpData uintptr) uintptr {
	if uMsg == BFFM_INITIALIZED {
		// 设置默认目录
		defaultPath := (*uint16)(unsafe.Pointer(lpData))
		if defaultPath != nil {
			syscall.SyscallN(procSendMessageTimeout.Addr(),
				uintptr(hwnd),
				uintptr(BFFM_SETSELECTIONW),
				uintptr(1), // TRUE = use path string
				uintptr(unsafe.Pointer(defaultPath)),
			)
		}
	}
	return 0
}

func browseForFolder(title, defaultPath string) (string, error) {
	// 初始化 COM
	ret, _, _ := syscall.SyscallN(procCoInitializeEx.Addr(), 0, COINIT_APARTMENTTHREADED)
	if ret != 0 && ret != 1 { // S_OK or S_FALSE
		return "", fmt.Errorf("COM 初始化失败")
	}
	defer syscall.SyscallN(procCoUninitialize.Addr())

	titlePtr, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return "", err
	}

	defaultPtr, _ := syscall.UTF16PtrFromString(defaultPath)

	// 显示名称缓冲区
	displayBuf := make([]uint16, MAX_PATH)

	bi := BROWSEINFOW{
		HwndOwner:      0, // 控制台程序无父窗口
		PidlRoot:       0,
		PszDisplayName: &displayBuf[0],
		LpszTitle:      titlePtr,
		UlFlags:        BIF_RETURNONLYFSDIRS | BIF_NEWDIALOGSTYLE | BIF_EDITBOX,
		Lpfn:           syscall.NewCallback(browseCallback),
		LParam:         uintptr(unsafe.Pointer(defaultPtr)),
	}

	pidl, _, _ := syscall.SyscallN(procSHBrowseForFolder.Addr(),
		uintptr(unsafe.Pointer(&bi)),
	)

	if pidl == 0 {
		return "", nil // 用户取消
	}

	defer syscall.SyscallN(procCoTaskMemFree.Addr(), pidl)

	pathBuf := make([]uint16, MAX_PATH)
	ret2, _, _ := syscall.SyscallN(procSHGetPathFromIDList.Addr(),
		pidl,
		uintptr(unsafe.Pointer(&pathBuf[0])),
	)

	if ret2 == 0 {
		return "", fmt.Errorf("获取路径失败")
	}

	return syscall.UTF16ToString(pathBuf), nil
}

// ============================================================================
// 注册表操作
// ============================================================================

func regOpenKey(key syscall.Handle, subKey string, samDesired uint32) (syscall.Handle, error) {
	subKeyPtr, err := syscall.UTF16PtrFromString(subKey)
	if err != nil {
		return 0, err
	}

	var hKey syscall.Handle
	ret, _, _ := syscall.SyscallN(procRegOpenKeyEx.Addr(),
		uintptr(key),
		uintptr(unsafe.Pointer(subKeyPtr)),
		0,
		uintptr(samDesired),
		uintptr(unsafe.Pointer(&hKey)),
	)

	if ret != 0 {
		return 0, syscall.Errno(ret)
	}
	return hKey, nil
}

func regCreateKey(key syscall.Handle, subKey string) (syscall.Handle, error) {
	subKeyPtr, err := syscall.UTF16PtrFromString(subKey)
	if err != nil {
		return 0, err
	}

	var hKey syscall.Handle
	var disposition uint32
	ret, _, _ := syscall.SyscallN(procRegCreateKeyEx.Addr(),
		uintptr(key),
		uintptr(unsafe.Pointer(subKeyPtr)),
		0,
		0,
		0,
		uintptr(KEY_ALL_ACCESS),
		0,
		uintptr(unsafe.Pointer(&hKey)),
		uintptr(unsafe.Pointer(&disposition)),
	)

	if ret != 0 {
		return 0, syscall.Errno(ret)
	}
	return hKey, nil
}

func regSetString(hKey syscall.Handle, name, value string) error {
	namePtr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	valuePtr, err := syscall.UTF16PtrFromString(value)
	if err != nil {
		return err
	}

	ret, _, _ := syscall.SyscallN(procRegSetValueEx.Addr(),
		uintptr(hKey),
		uintptr(unsafe.Pointer(namePtr)),
		0,
		uintptr(REG_SZ),
		uintptr(unsafe.Pointer(valuePtr)),
		uintptr(len(value)*2+2), // 字节数 (含 null terminator)
	)

	if ret != 0 {
		return syscall.Errno(ret)
	}
	return nil
}

func regSetDword(hKey syscall.Handle, name string, value uint32) error {
	namePtr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return err
	}

	ret, _, _ := syscall.SyscallN(procRegSetValueEx.Addr(),
		uintptr(hKey),
		uintptr(unsafe.Pointer(namePtr)),
		0,
		uintptr(REG_DWORD),
		uintptr(unsafe.Pointer(&value)),
		4,
	)

	if ret != 0 {
		return syscall.Errno(ret)
	}
	return nil
}

func regGetString(hKey syscall.Handle, name string) (string, error) {
	namePtr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return "", err
	}

	buf := make([]uint16, 2048)
	bufSize := uint32(len(buf) * 2)
	var valueType uint32

	ret, _, _ := syscall.SyscallN(procRegQueryValueEx.Addr(),
		uintptr(hKey),
		uintptr(unsafe.Pointer(namePtr)),
		0,
		uintptr(unsafe.Pointer(&valueType)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&bufSize)),
	)

	if ret != 0 {
		return "", syscall.Errno(ret)
	}

	return syscall.UTF16ToString(buf[:bufSize/2]), nil
}

func regClose(hKey syscall.Handle) {
	syscall.SyscallN(procRegCloseKey.Addr(), uintptr(hKey))
}

func regDeleteKey(key syscall.Handle, subKey string) error {
	subKeyPtr, err := syscall.UTF16PtrFromString(subKey)
	if err != nil {
		return err
	}

	ret, _, _ := syscall.SyscallN(procRegDeleteKeyEx.Addr(),
		uintptr(key),
		uintptr(unsafe.Pointer(subKeyPtr)),
		0, // 仅 64 位视图
		0,
	)

	if ret != 0 {
		return syscall.Errno(ret)
	}
	return nil
}

// ============================================================================
// 环境变量操作
// ============================================================================

func getUserPath() (string, error) {
	hKey, err := regOpenKey(HKEY_CURRENT_USER, "Environment", KEY_READ)
	if err != nil {
		return "", err
	}
	defer regClose(hKey)

	val, err := regGetString(hKey, "PATH")
	if err != nil {
		// PATH 可能不存在
		return "", nil
	}
	return val, nil
}

func setUserPath(newPath string) error {
	hKey, err := regOpenKey(HKEY_CURRENT_USER, "Environment", KEY_WRITE)
	if err != nil {
		// 如果打不开，尝试创建（实际上 Environment 键始终存在）
		return fmt.Errorf("无法打开用户环境变量: %w", err)
	}
	defer regClose(hKey)

	return regSetString(hKey, "PATH", newPath)
}

func broadcastEnvChange() {
	envPtr, _ := syscall.UTF16PtrFromString("Environment")
	syscall.SyscallN(procSendMessageTimeout.Addr(),
		HWND_BROADCAST,
		uintptr(WM_SETTINGCHANGE),
		0,
		uintptr(unsafe.Pointer(envPtr)),
		SMTO_ABORTIFHUNG,
		5000,
		0,
	)
}

func addToPath(installDir string) error {
	currentPath, err := getUserPath()
	if err != nil {
		return fmt.Errorf("读取 PATH 失败: %w", err)
	}

	// 规范化比较
	normalizedInstall := strings.TrimRight(installDir, "\\/")
	normalizedInstall = strings.ToLower(normalizedInstall)

	// 检查是否已在 PATH 中
	entries := strings.Split(currentPath, ";")
	for _, entry := range entries {
		normalized := strings.TrimRight(strings.TrimSpace(entry), "\\/")
		normalized = strings.ToLower(normalized)
		if normalized == normalizedInstall {
			return nil // 已存在
		}
	}

	// 追加到 PATH
	var newPath string
	if currentPath == "" {
		newPath = installDir
	} else {
		newPath = currentPath + ";" + installDir
	}

	return setUserPath(newPath)
}

func removeFromPath(installDir string) error {
	currentPath, err := getUserPath()
	if err != nil {
		return fmt.Errorf("读取 PATH 失败: %w", err)
	}

	normalizedInstall := strings.TrimRight(strings.ToLower(installDir), "\\/")

	// 过滤掉安装目录
	entries := strings.Split(currentPath, ";")
	var newEntries []string
	for _, entry := range entries {
		trimmed := strings.TrimSpace(entry)
		if trimmed == "" {
			continue
		}
		normalized := strings.TrimRight(strings.ToLower(trimmed), "\\/")
		if normalized != normalizedInstall {
			newEntries = append(newEntries, trimmed)
		}
	}

	newPath := strings.Join(newEntries, ";")
	if newPath == currentPath {
		return nil // 未找到安装目录
	}

	return setUserPath(newPath)
}

// ============================================================================
// 安装
// ============================================================================

func getDefaultInstallDir() string {
	localAppData := os.Getenv("LOCALAPPDATA")
	if localAppData == "" {
		localAppData = filepath.Join(os.Getenv("USERPROFILE"), "AppData", "Local")
	}
	return filepath.Join(localAppData, "Programs", "flash_notify")
}

func getSelfPath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return exe, nil
}

func install() {
	// 设置 DPI 感知
	syscall.SyscallN(procSetProcessDPIAware.Addr())

	// 检查是否已安装
	existingDir := getExistingInstall()
	if existingDir != "" {
		fmt.Printf("检测到已安装版本: %s\n", existingDir)
		fmt.Println()
		fmt.Println("  1. 覆盖安装（更新）")
		fmt.Println("  2. 先卸载再重新安装")
		fmt.Println("  3. 退出")
		fmt.Print("\n请选择 [1/2/3]: ")

		var choice string
		fmt.Scanln(&choice)
		switch choice {
		case "2":
			fmt.Println()
			doUninstall(existingDir)
			fmt.Println()
		case "3":
			fmt.Println("已取消。")
			return
		default:
			fmt.Println("将覆盖安装...")
		}
		fmt.Println()
	}

	// 默认安装目录
	defaultDir := getDefaultInstallDir()

	fmt.Println("请选择 flash_notify 的安装目录：")
	fmt.Println()

	installDir, err := browseForFolder("选择安装目录 - Flash Notify", defaultDir)
	if err != nil {
		fmt.Printf("错误: %v\n", err)
		pressEnter()
		return
	}

	if installDir == "" {
		fmt.Println("已取消安装。")
		return
	}

	fmt.Println()
	fmt.Printf("安装目录: %s\n", installDir)
	fmt.Println()

	// 创建目录
	if err := os.MkdirAll(installDir, 0755); err != nil {
		fmt.Printf("错误: 无法创建目录: %v\n", err)
		pressEnter()
		return
	}

	// 释放 flash_notify.exe
	flashExePath := filepath.Join(installDir, EXE_NAME)
	fmt.Printf("正在安装 %s...\n", EXE_NAME)
	if err := os.WriteFile(flashExePath, flashNotifyData, 0755); err != nil {
		fmt.Printf("错误: 无法写入文件: %v\n", err)
		pressEnter()
		return
	}

	// 释放卸载程序（自身副本）
	selfPath, err := getSelfPath()
	if err != nil {
		fmt.Printf("警告: 无法获取安装程序路径: %v\n", err)
	} else {
		uninstPath := filepath.Join(installDir, UNINST_NAME)
		fmt.Printf("正在安装卸载程序...\n")
		selfData, err := os.ReadFile(selfPath)
		if err != nil {
			fmt.Printf("警告: 无法复制卸载程序: %v\n", err)
		} else {
			if err := os.WriteFile(uninstPath, selfData, 0755); err != nil {
				fmt.Printf("警告: 无法写入卸载程序: %v\n", err)
			}
		}
	}

	// 配置 PATH
	fmt.Println("正在配置 PATH 环境变量...")
	if err := addToPath(installDir); err != nil {
		fmt.Printf("警告: 无法配置 PATH: %v\n", err)
		fmt.Println("请手动将以下目录添加到用户 PATH:")
		fmt.Printf("  %s\n", installDir)
	} else {
		fmt.Println("✓ PATH 已配置")
	}

	// 写入卸载信息到注册表
	fmt.Println("正在注册卸载信息...")
	if err := writeUninstallReg(installDir); err != nil {
		fmt.Printf("警告: 无法写入卸载信息: %v\n", err)
	} else {
		fmt.Println("✓ 卸载信息已注册")
	}

	// 广播环境变量更改
	broadcastEnvChange()

	fmt.Println()
	fmt.Println("==============================================")
	fmt.Println("  安装完成！")
	fmt.Println("==============================================")
	fmt.Println()
	fmt.Println("从现在起你可以在任意目录使用:")
	fmt.Println("  flash_notify #55bd58")
	fmt.Println()
	fmt.Println("（新打开的终端窗口生效）")
	fmt.Println()
	fmt.Printf("卸载方式:\n")
	fmt.Printf("  1. 运行: %s\n", filepath.Join(installDir, UNINST_NAME))
	fmt.Printf("  2. Windows 设置 → 应用 → 已安装的应用 → Flash Notify → 卸载\n")
	fmt.Println()

	pressEnter()
}

// ============================================================================
// 卸载
// ============================================================================

func getExistingInstall() string {
	hKey, err := regOpenKey(HKEY_CURRENT_USER, REG_UNINST, KEY_READ)
	if err != nil {
		return ""
	}
	defer regClose(hKey)

	dir, err := regGetString(hKey, "InstallLocation")
	if err != nil {
		return ""
	}
	return dir
}

func doUninstall(installDir string) bool {
	fmt.Println("正在卸载 Flash Notify...")
	fmt.Println()

	if installDir == "" {
		installDir = getExistingInstall()
	}

	if installDir == "" {
		fmt.Println("未找到已安装的 flash_notify。")
		return false
	}

	fmt.Printf("安装目录: %s\n", installDir)

	// 删除 flash_notify.exe
	flashExe := filepath.Join(installDir, EXE_NAME)
	if _, err := os.Stat(flashExe); err == nil {
		fmt.Printf("删除 %s...\n", EXE_NAME)
		if err := os.Remove(flashExe); err != nil {
			fmt.Printf("警告: 无法删除 %s: %v\n", flashExe, err)
		}
	}

	// 删除卸载程序
	uninstExe := filepath.Join(installDir, UNINST_NAME)
	if _, err := os.Stat(uninstExe); err == nil {
		fmt.Printf("删除 %s...\n", UNINST_NAME)
		if err := os.Remove(uninstExe); err != nil {
			fmt.Printf("警告: 无法删除 %s: %v\n", uninstExe, err)
		}
	}

	// 从 PATH 移除
	fmt.Println("正在清理 PATH 环境变量...")
	if err := removeFromPath(installDir); err != nil {
		fmt.Printf("警告: PATH 清理失败: %v\n", err)
	} else {
		fmt.Println("✓ PATH 已清理")
	}

	// 删除注册表卸载项
	fmt.Println("正在删除卸载信息...")
	if err := regDeleteKey(HKEY_CURRENT_USER, REG_UNINST); err != nil {
		fmt.Printf("警告: 无法删除注册表项: %v\n", err)
	} else {
		fmt.Println("✓ 卸载信息已删除")
	}

	// 尝试删除安装目录（如果为空）
	if isEmpty, _ := isDirEmpty(installDir); isEmpty {
		os.Remove(installDir)
	}

	// 广播
	broadcastEnvChange()

	fmt.Println()
	fmt.Println("卸载完成！")

	return true
}

func uninstall() {
	if !doUninstall("") {
		pressEnter()
	} else {
		pressEnter()
	}
}

func isDirEmpty(path string) (bool, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return false, err
	}
	return len(entries) == 0, nil
}

// ============================================================================
// 注册表卸载信息
// ============================================================================

func writeUninstallReg(installDir string) error {
	hKey, err := regCreateKey(HKEY_CURRENT_USER, REG_UNINST)
	if err != nil {
		return err
	}
	defer regClose(hKey)

	uninstPath := filepath.Join(installDir, UNINST_NAME)

	regSetString(hKey, "DisplayName", APP_NAME)
	regSetString(hKey, "DisplayVersion", APP_VERSION)
	regSetString(hKey, "Publisher", APP_PUBLISHER)
	regSetString(hKey, "InstallLocation", installDir)
	regSetString(hKey, "UninstallString", uninstPath)
	regSetDword(hKey, "NoModify", 1)
	regSetDword(hKey, "NoRepair", 1)

	return nil
}

// ============================================================================
// 主函数
// ============================================================================

func main() {
	// 启动时尝试设置 DPI（忽略失败）
	syscall.SyscallN(procSetProcessDPIAware.Addr())

	// 解析命令行
	if len(os.Args) >= 2 {
		arg := strings.ToLower(os.Args[1])
		switch arg {
		case "/u", "/uninstall", "-u", "--uninstall":
			showBanner()
			uninstall()
			return
		case "/?", "/h", "-h", "--help":
			showBanner()
			showUsage()
			return
		}
	}

	// 检查是否被作为卸载程序调用（通过文件名判断）
	selfName := strings.ToLower(filepath.Base(os.Args[0]))
	if strings.HasPrefix(selfName, "uninstall") {
		showBanner()
		uninstall()
		return
	}

	showBanner()
	install()
}

// 防止控制台立即关闭（当被作为卸载程序调用时）
func init() {
	// 如果作为卸载程序运行且无参数，也进入卸载流程
	// 这个逻辑在 main 中通过文件名判断
}

// go build 需要用到 exec 包（通过 os/exec 但当前未直接使用，保留导入以防未来需要）
var _ = exec.Command
