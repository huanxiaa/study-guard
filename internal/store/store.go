// Package store 负责配置与监督日志的本地持久化。
// 全部数据留在本机，不上传，不联网同步。
package store

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"study-guard/internal/coach"
)

// Config 是用户的全部可配置项。
type Config struct {
	Goal          string  `json:"goal"`          // 学习目标
	Plan          string  `json:"plan"`          // 目标拆解，可空
	ProjectDir    string  `json:"projectDir"`    // 要监督的项目目录
	APIKey        string  `json:"apiKey"`        // DeepSeek API Key
	Model         string  `json:"model"`         // 模型名
	IntervalMin   int     `json:"intervalMin"`   // 检查间隔（分钟）
	MinConfidence float64 `json:"minConfidence"` // 打断所需的最低置信度
	MaxDiffChars  int     `json:"maxDiffChars"`  // 单次送入模型的 diff 上限
}

// DefaultConfig 返回一份可直接用的默认配置。
func DefaultConfig() Config {
	return Config{
		Model:         "deepseek-chat",
		IntervalMin:   5,
		MinConfidence: 0.75,
		MaxDiffChars:  6000,
	}
}

// Record 是一条监督记录。
type Record struct {
	At       time.Time     `json:"at"`
	WinTitle string        `json:"winTitle"`
	EditFile string        `json:"editFile"`
	Skipped  bool          `json:"skipped"` // 无变化跳过，未调用模型
	Error    string        `json:"error"`   // 调用失败时的原因
	Verdict  coach.Verdict `json:"verdict"`
}

// Dir 返回数据根目录，不存在则创建。
func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "StudyGuard")
	if err := os.MkdirAll(filepath.Join(dir, "logs"), 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

func configPath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

// LoadConfig 读取配置，文件不存在时返回默认值。
func LoadConfig() (Config, error) {
	cfg := DefaultConfig()
	p, err := configPath()
	if err != nil {
		return cfg, err
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return DefaultConfig(), err
	}
	applyDefaults(&cfg)
	return cfg, nil
}

// SaveConfig 写入配置。
func SaveConfig(cfg Config) error {
	applyDefaults(&cfg)
	p, err := configPath()
	if err != nil {
		return err
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, raw, 0o600)
}

func applyDefaults(cfg *Config) {
	d := DefaultConfig()
	if cfg.Model == "" {
		cfg.Model = d.Model
	}
	if cfg.IntervalMin < 1 {
		cfg.IntervalMin = d.IntervalMin
	}
	if cfg.MinConfidence <= 0 {
		cfg.MinConfidence = d.MinConfidence
	}
	if cfg.MaxDiffChars <= 0 {
		cfg.MaxDiffChars = d.MaxDiffChars
	}
}

// AppendRecord 追加一条记录到当天的日志文件。
func AppendRecord(r Record) error {
	dir, err := Dir()
	if err != nil {
		return err
	}
	name := r.At.Format("2006-01-02") + ".jsonl"
	f, err := os.OpenFile(filepath.Join(dir, "logs", name), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()

	line, err := json.Marshal(r)
	if err != nil {
		return err
	}
	_, err = f.Write(append(line, '\n'))
	return err
}

// RecentRecords 返回最近的若干条记录，新的在前。
func RecentRecords(limit int) ([]Record, error) {
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	name := time.Now().Format("2006-01-02") + ".jsonl"
	f, err := os.Open(filepath.Join(dir, "logs", name))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()

	var all []Record
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		var r Record
		if json.Unmarshal(sc.Bytes(), &r) == nil {
			all = append(all, r)
		}
	}

	// 倒序取最近 limit 条
	out := make([]Record, 0, limit)
	for i := len(all) - 1; i >= 0 && len(out) < limit; i-- {
		out = append(out, all[i])
	}
	return out, nil
}
