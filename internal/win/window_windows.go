//go:build windows

// Package win 封装对本机活动窗口的只读探测。
// 只取窗口标题与所属进程名，不做任何截图或键鼠录制。
package win

import (
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32                         = windows.NewLazySystemDLL("user32.dll")
	kernel32                       = windows.NewLazySystemDLL("kernel32.dll")
	procGetForegroundWindow        = user32.NewProc("GetForegroundWindow")
	procGetWindowTextW             = user32.NewProc("GetWindowTextW")
	procGetWindowThreadProcessId   = user32.NewProc("GetWindowThreadProcessId")
	procQueryFullProcessImageNameW = kernel32.NewProc("QueryFullProcessImageNameW")
)

// ActiveWindow 描述当前处于前台的窗口。
type ActiveWindow struct {
	Title    string // 窗口标题
	ProcName string // 进程可执行文件名，如 Code.exe
	PID      uint32
}

// GetActiveWindow 返回当前前台窗口的信息。取不到时返回零值，不报错。
func GetActiveWindow() ActiveWindow {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return ActiveWindow{}
	}

	buf := make([]uint16, 512)
	n, _, _ := procGetWindowTextW.Call(
		hwnd,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
	)
	var title string
	if n > 0 && int(n) <= len(buf) {
		title = windows.UTF16ToString(buf[:n])
	}

	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))

	return ActiveWindow{
		Title:    title,
		ProcName: processName(pid),
		PID:      pid,
	}
}

// processName 通过 PID 取可执行文件名。
func processName(pid uint32) string {
	if pid == 0 {
		return ""
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)

	buf := make([]uint16, windows.MAX_PATH)
	size := uint32(len(buf))
	r, _, _ := procQueryFullProcessImageNameW.Call(
		uintptr(h),
		0,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
	)
	if r == 0 {
		return ""
	}
	full := windows.UTF16ToString(buf[:size])
	if i := strings.LastIndexAny(full, `\/`); i >= 0 {
		full = full[i+1:]
	}
	return full
}

// EditorFileFromTitle 从编辑器窗口标题里解析出正在编辑的文件名。
// 常见形态：
//   "app.vue - project - Visual Studio Code"
//   "● app.vue - project - Visual Studio Code"          （有未保存改动）
//   "a.ts: 变更前 ↔ 变更后 (a.ts) - p - Visual Studio Code"（diff 对比视图）
func EditorFileFromTitle(title string) string {
	if title == "" {
		return ""
	}
	parts := strings.Split(title, " - ")
	if len(parts) < 2 {
		return ""
	}

	name := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(parts[0]), "●"))

	// diff 视图：冒号前是同名文件
	if i := strings.Index(name, ":"); i > 0 {
		if cand := strings.TrimSpace(name[:i]); hasSourceExt(cand) {
			return cand
		}
	}
	// diff 视图另一种写法：括号里是文件名
	if i := strings.LastIndex(name, "("); i > 0 {
		if cand := strings.TrimSpace(strings.TrimSuffix(name[i+1:], ")")); hasSourceExt(cand) {
			return cand
		}
	}
	if hasSourceExt(name) {
		return name
	}
	// 兜底：本身就是干净的文件名（不含路径分隔符、长度合理）
	if name != "" && len(name) < 80 && !strings.ContainsAny(name, `/\`) {
		return name
	}
	return ""
}

func hasSourceExt(s string) bool {
	ext := strings.ToLower(filepath.Ext(s))
	switch ext {
	case ".go", ".ts", ".tsx", ".js", ".jsx", ".vue", ".css", ".scss",
		".less", ".json", ".md", ".py", ".java", ".sql", ".yaml", ".yml",
		".html", ".xml", ".sh", ".rs", ".c", ".cpp", ".h":
		return true
	}
	return false
}
