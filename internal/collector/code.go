// Package collector 负责采集"你现在在写什么"的客观证据。
// 只读取 git 工作区改动与最近被修改的文本文件，不读取无关文件。
package collector

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// CodeSnapshot 是一次代码采集的结果。
type CodeSnapshot struct {
	HasGit  bool     // 项目是否为 git 仓库
	Stat    string   // git diff --stat 的摘要
	Diff    string   // 实际改动内容（已截断）
	Changed int      // 改动的文件数
	Recent  []string // 最近 10 分钟内修改过的文件（无 git 时使用）
}

// Empty 表示这次采集没有任何代码变动，可以用来跳过 LLM 调用省成本。
func (c CodeSnapshot) Empty() bool {
	return strings.TrimSpace(c.Diff) == "" && len(c.Recent) == 0
}

// Collect 采集指定目录下的代码改动。
func Collect(projectDir string, maxChars int) CodeSnapshot {
	if strings.TrimSpace(projectDir) == "" {
		return CodeSnapshot{}
	}
	if info, err := os.Stat(projectDir); err != nil || !info.IsDir() {
		return CodeSnapshot{}
	}

	if isGitRepo(projectDir) {
		return collectGit(projectDir, maxChars)
	}
	return collectRecentFiles(projectDir)
}

func isGitRepo(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}

func collectGit(dir string, maxChars int) CodeSnapshot {
	snap := CodeSnapshot{HasGit: true}

	stat := runGit(dir, "diff", "--stat", "HEAD")
	snap.Stat = stat

	diff := runGit(dir, "diff", "--unified=1", "HEAD")
	// 未提交的新文件不会出现在 diff 里，单独补充清单
	untracked := runGit(dir, "ls-files", "--others", "--exclude-standard")
	if untracked != "" {
		lines := splitLines(untracked)
		snap.Stat += "\n未跟踪文件:\n" + strings.Join(lines, "\n")
	}

	snap.Changed = len(splitLines(stat))
	snap.Diff = truncate(diff, maxChars)
	return snap
}

func runGit(dir string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()

	full := append([]string{"-C", dir}, args...)
	cmd := exec.CommandContext(ctx, "git", full...)
	cmd.Env = append(os.Environ(), "GIT_PAGER=cat")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// collectRecentFiles 在非 git 目录下兜底：找最近 10 分钟被写过的源码文件。
func collectRecentFiles(dir string) CodeSnapshot {
	var recent []string
	cutoff := time.Now().Add(-10 * time.Minute)

	skipDirs := map[string]bool{
		"node_modules": true, ".git": true, "dist": true, "build": true,
		"out": true, "coverage": true, ".next": true, "vendor": true,
		"target": true, ".idea": true, ".vscode": true,
	}

	// 防止选到超大目录时每次检查都全盘遍历
	visited := 0
	const maxVisit = 8000
	const maxDepth = 6
	baseDepth := strings.Count(filepath.Clean(dir), string(filepath.Separator))

	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if visited > maxVisit {
			return filepath.SkipAll
		}
		if d.IsDir() {
			if skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			// 先判断是不是根目录本身，再算深度
			if path != dir && strings.Count(path, string(filepath.Separator))-baseDepth >= maxDepth {
				return filepath.SkipDir
			}
			return nil
		}
		visited++
		// 只看源码类文件，避免把日志、图片算进来
		if !isSourceFile(path) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if info.ModTime().After(cutoff) {
			rel, _ := filepath.Rel(dir, path)
			recent = append(recent, rel)
		}
		if len(recent) > 20 {
			return filepath.SkipAll
		}
		return nil
	})

	sort.Strings(recent)
	return CodeSnapshot{Recent: recent, Changed: len(recent)}
}

func isSourceFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".go", ".ts", ".tsx", ".js", ".jsx", ".vue", ".css", ".scss",
		".less", ".json", ".md", ".py", ".java", ".sql", ".yaml", ".yml":
		return true
	}
	return false
}

func splitLines(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	var out []string
	for _, line := range strings.Split(s, "\n") {
		if strings.TrimSpace(line) != "" {
			out = append(out, line)
		}
	}
	return out
}

func truncate(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	// 截断时保留尾部，因为最新改动通常在后面
	return "…（前段省略）\n" + s[len(s)-max:]
}
