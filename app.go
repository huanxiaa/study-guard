package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"time"

	"study-guard/internal/guard"
	"study-guard/internal/store"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// App 是暴露给前端的门面。
type App struct {
	ctx context.Context

	mu sync.Mutex
	g  *guard.Guard
}

// NewApp 构造应用实例。
func NewApp() *App {
	return &App{}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx

	cfg, err := store.LoadConfig()
	if err != nil {
		runtime.LogWarningf(ctx, "读取配置失败: %v", err)
	}

	g := guard.New(cfg)
	g.OnRecord = func(rec store.Record) {
		runtime.EventsEmit(a.ctx, "record", rec)
	}
	g.OnStatus = func(st guard.Status) {
		runtime.EventsEmit(a.ctx, "status", st)
	}
	g.OnAlert = func(rec store.Record) {
		// 需要干预：把窗口抬到最前面，但不抢输入焦点
		runtime.WindowShow(a.ctx)
		runtime.WindowSetAlwaysOnTop(a.ctx, true)
		runtime.EventsEmit(a.ctx, "alert", rec)
	}

	a.mu.Lock()
	a.g = g
	a.mu.Unlock()
}

func (a *App) shutdown(ctx context.Context) {
	a.mu.Lock()
	g := a.g
	a.mu.Unlock()
	if g != nil {
		g.Stop()
	}
}

// ---------- 配置 ----------

// GetConfig 返回当前配置。
func (a *App) GetConfig() (store.Config, error) {
	return store.LoadConfig()
}

// SaveConfig 保存配置，并同步给正在运行的监督循环。
func (a *App) SaveConfig(cfg store.Config) error {
	if err := store.SaveConfig(cfg); err != nil {
		return err
	}
	a.mu.Lock()
	g := a.g
	a.mu.Unlock()
	if g != nil {
		g.UpdateConfig(cfg)
	}
	return nil
}

// ---------- 运行控制 ----------

// Start 开始监督。
func (a *App) Start() error {
	cfg, err := store.LoadConfig()
	if err != nil {
		return err
	}
	a.mu.Lock()
	g := a.g
	a.mu.Unlock()
	if g == nil {
		return errors.New("应用尚未就绪")
	}
	g.UpdateConfig(cfg)
	return g.Start()
}

// Stop 停止监督。
func (a *App) Stop() {
	a.mu.Lock()
	g := a.g
	a.mu.Unlock()
	if g != nil {
		g.Stop()
	}
}

// GetStatus 返回当前运行状态。
func (a *App) GetStatus() guard.Status {
	a.mu.Lock()
	g := a.g
	a.mu.Unlock()
	if g == nil {
		return guard.Status{}
	}
	return g.Status()
}

// CheckNow 立刻检查一次。
func (a *App) CheckNow() {
	a.mu.Lock()
	g := a.g
	a.mu.Unlock()
	if g != nil {
		g.CheckNow()
	}
}

// DismissAlert 用户确认知悉后，取消窗口置顶。
func (a *App) DismissAlert() {
	runtime.WindowSetAlwaysOnTop(a.ctx, false)
}

// ---------- 记录 ----------

// GetRecords 返回今天最近的监督记录。
func (a *App) GetRecords(limit int) ([]store.Record, error) {
	if limit <= 0 {
		limit = 50
	}
	recs, err := store.RecentRecords(limit)
	if err != nil {
		return nil, err
	}
	if recs == nil {
		recs = []store.Record{}
	}
	return recs, nil
}

// ---------- 辅助 ----------

// PickProjectDir 打开目录选择框。
func (a *App) PickProjectDir() (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "选择要被监督的项目目录",
	})
}

// OpenDataDir 在资源管理器中打开数据目录。
func (a *App) OpenDataDir() error {
	dir, err := store.Dir()
	if err != nil {
		return err
	}
	return exec.Command("explorer", dir).Start()
}

// TestAPI 验证 API Key 是否可用，不消耗对话额度。
func (a *App) TestAPI(apiKey, model string) (string, error) {
	if strings.TrimSpace(apiKey) == "" {
		return "", errors.New("API Key 为空")
	}
	if strings.TrimSpace(model) == "" {
		model = "deepseek-chat"
	}

	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.deepseek.com/models", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("连接失败: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	switch resp.StatusCode {
	case http.StatusOK:
		return "API Key 有效，可以开始监督", nil
	case http.StatusUnauthorized:
		return "", errors.New("API Key 无效（401），请检查是否复制完整")
	default:
		return "", fmt.Errorf("返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
}
