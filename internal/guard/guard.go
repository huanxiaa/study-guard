// Package guard 是监督循环的本体：定时采集、判断是否需要模型介入、记录结果。
package guard

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"

	"study-guard/internal/coach"
	"study-guard/internal/collector"
	"study-guard/internal/store"
	"study-guard/internal/win"
)

// Status 是推给前端的运行状态。
type Status struct {
	Running    bool      `json:"running"`
	StartAt    time.Time `json:"startAt"`
	LastRun    time.Time `json:"lastRun"`
	NextRun    time.Time `json:"nextRun"`
	Checks     int       `json:"checks"`
	Alerts     int       `json:"alerts"`
	IdleStreak int       `json:"idleStreak"`
}

// Guard 维护一次学习监督的完整生命周期。
type Guard struct {
	mu     sync.Mutex
	cfg    store.Config
	client *coach.Client
	cancel context.CancelFunc

	status   Status
	lastHash string
	idleSeq  int

	// OnRecord 每次 tick 结束后回调，用于推送前端。
	OnRecord func(store.Record)
	// OnAlert 当判断需要打断时回调，用于弹窗与置顶。
	OnAlert func(store.Record)
	// OnStatus 状态变化回调。
	OnStatus func(Status)
}

// New 创建一个 Guard。
func New(cfg store.Config) *Guard {
	return &Guard{
		cfg:    cfg,
		client: coach.New(cfg.APIKey, cfg.Model),
	}
}

// UpdateConfig 在运行中更新配置，立即对下一次 tick 生效。
func (g *Guard) UpdateConfig(cfg store.Config) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cfg = cfg
	g.client = coach.New(cfg.APIKey, cfg.Model)
}

// Start 开始监督。
func (g *Guard) Start() error {
	g.mu.Lock()
	if g.status.Running {
		g.mu.Unlock()
		return fmt.Errorf("已经在监督中了")
	}
	if strings.TrimSpace(g.cfg.Goal) == "" {
		g.mu.Unlock()
		return fmt.Errorf("请先填写学习目标")
	}
	if strings.TrimSpace(g.cfg.APIKey) == "" {
		g.mu.Unlock()
		return fmt.Errorf("请先填写 DeepSeek API Key")
	}

	ctx, cancel := context.WithCancel(context.Background())
	g.cancel = cancel
	g.status = Status{
		Running: true,
		StartAt: time.Now(),
	}
	g.lastHash = ""
	g.idleSeq = 0
	g.emitStatusLocked()
	g.mu.Unlock()

	go g.loop(ctx)
	return nil
}

// Stop 停止监督。
func (g *Guard) Stop() {
	g.mu.Lock()
	if g.cancel != nil {
		g.cancel()
		g.cancel = nil
	}
	g.status.Running = false
	g.emitStatusLocked()
	g.mu.Unlock()
}

// Status 返回当前状态快照。
func (g *Guard) Status() Status {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.status
}

// CheckNow 立即执行一次检查，不影响定时节奏。
func (g *Guard) CheckNow() {
	g.mu.Lock()
	cfg := g.cfg
	running := g.status.Running
	g.mu.Unlock()
	if !running {
		return
	}
	go g.tick(context.Background(), cfg)
}

func (g *Guard) loop(ctx context.Context) {
	g.tick(ctx, g.currentConfig())
	for {
		g.mu.Lock()
		interval := time.Duration(g.cfg.IntervalMin) * time.Minute
		g.status.NextRun = time.Now().Add(interval)
		g.emitStatusLocked()
		g.mu.Unlock()

		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
			g.tick(ctx, g.currentConfig())
		}
	}
}

func (g *Guard) currentConfig() store.Config {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.cfg
}

func (g *Guard) tick(ctx context.Context, cfg store.Config) {
	if ctx.Err() != nil {
		return
	}

	aw := win.GetActiveWindow()
	editFile := win.EditorFileFromTitle(aw.Title)
	code := collector.Collect(cfg.ProjectDir, cfg.MaxDiffChars)

	rec := store.Record{
		At:       time.Now(),
		WinTitle: aw.Title,
		EditFile: editFile,
	}

	// 指纹用于判断"这段时间是不是白跑"
	fp := fingerprint(aw.Title, editFile, code.Diff, code.Recent)

	g.mu.Lock()
	sameAsLast := fp == g.lastHash && g.lastHash != ""
	if sameAsLast {
		g.idleSeq++
	} else {
		g.idleSeq = 0
	}
	g.lastHash = fp
	idleSeq := g.idleSeq
	interval := time.Duration(cfg.IntervalMin) * time.Minute
	g.status.LastRun = time.Now()
	g.status.Checks++
	g.status.IdleStreak = idleSeq
	g.mu.Unlock()

	// 代码和窗口都没变化，且还没到"疑似卡住"的程度：跳过模型调用，直接省下这次钱
	if sameAsLast && idleSeq < 3 {
		rec.Skipped = true
		g.finish(rec, interval)
		return
	}

	in := coach.Input{
		Goal:       cfg.Goal,
		Plan:       cfg.Plan,
		WinTitle:   aw.Title,
		ProcName:   aw.ProcName,
		EditFile:   editFile,
		GitStat:    code.Stat,
		Diff:       code.Diff,
		Recent:     code.Recent,
		ElapsedMin: int(interval.Minutes()),
	}
	if sameAsLast && idleSeq >= 3 {
		in.Plan = strings.TrimSpace(in.Plan + fmt.Sprintf(
			"\n（注意：该用户已连续约 %d 分钟没有产生任何代码改动，也没有切换窗口，可能卡住了。）",
			idleSeq*cfg.IntervalMin))
	}

	callCtx, cancel := context.WithTimeout(ctx, 70*time.Second)
	defer cancel()

	verdict, err := g.client.Analyze(callCtx, in)
	if err != nil {
		rec.Error = err.Error()
		g.finish(rec, interval)
		return
	}

	// 置信度阈值在这里再兜一次底，避免模型误报
	if verdict.Confidence < cfg.MinConfidence {
		verdict.Interrupt = false
	}
	rec.Verdict = verdict
	g.finish(rec, interval)
}

// finish 落盘并通知前端。
func (g *Guard) finish(rec store.Record, interval time.Duration) {
	_ = store.AppendRecord(rec)

	g.mu.Lock()
	if rec.Verdict.Interrupt {
		g.status.Alerts++
	}
	g.status.NextRun = time.Now().Add(interval)
	g.emitStatusLocked()
	g.mu.Unlock()

	if g.OnRecord != nil {
		g.OnRecord(rec)
	}
	if rec.Verdict.Interrupt && g.OnAlert != nil {
		g.OnAlert(rec)
	}
}

func (g *Guard) emitStatusLocked() {
	if g.OnStatus != nil {
		g.OnStatus(g.status)
	}
}

func fingerprint(parts ...any) string {
	h := sha256.New()
	for _, p := range parts {
		switch v := p.(type) {
		case string:
			h.Write([]byte(v))
		case []string:
			h.Write([]byte(strings.Join(v, "|")))
		}
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}
