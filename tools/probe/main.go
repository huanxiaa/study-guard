// 临时探针：验证活动窗口与代码采集是否工作，不参与正式构建。
package main

import (
	"fmt"
	"os"

	"study-guard/internal/collector"
	"study-guard/internal/win"
)

func main() {
	aw := win.GetActiveWindow()
	fmt.Println("=== 活动窗口 ===")
	fmt.Printf("标题: %s\n", aw.Title)
	fmt.Printf("进程: %s (PID %d)\n", aw.ProcName, aw.PID)
	fmt.Printf("解析出的文件: %q\n", win.EditorFileFromTitle(aw.Title))

	// 默认采集当前工作目录，也可以显式传入路径：go run ./tools/probe <目录>
	dir, err := os.Getwd()
	if err != nil {
		fmt.Println("无法获取当前目录:", err)
		return
	}
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}

	fmt.Println("\n=== 代码采集 ===")
	fmt.Printf("目录: %s\n", dir)
	c := collector.Collect(dir, 300)
	fmt.Printf("是 git 仓库: %v | 变更数: %d | 空快照: %v\n", c.HasGit, c.Changed, c.Empty())
	if c.Stat != "" {
		fmt.Printf("stat:\n%s\n", c.Stat)
	}
	if len(c.Recent) > 0 {
		fmt.Printf("最近修改(%d): %v\n", len(c.Recent), c.Recent)
	}
	if c.Diff != "" {
		fmt.Printf("diff 前 300 字:\n%s\n", c.Diff)
	}
}
