// Package coach 负责把"客观证据"交给大模型，得到一次克制、可执行的判断。
// 设计原则：宁可漏报，不可误报。风格偏好不算问题，只有明确错误或明显跑偏才打断。
package coach

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Verdict 是一次监督判断的结果。
type Verdict struct {
	Status     string  `json:"status"`     // on_track | off_track | stuck | error
	Confidence float64 `json:"confidence"` // 0~1，低于阈值不打断
	Headline   string  `json:"headline"`   // 一句话结论
	Issue      string  `json:"issue"`      // 问题关键（可为空）
	Hint       string  `json:"hint"`       // 具体怎么改（可为空）
	Interrupt  bool    `json:"interrupt"`  // 是否真的需要打断用户
}

// Input 是喂给模型的一次上下文。
type Input struct {
	Goal       string
	Plan       string
	WinTitle   string
	ProcName   string
	EditFile   string
	GitStat    string
	Diff       string
	Recent     []string
	ElapsedMin int
}

// Client 调用 OpenAI 兼容接口，默认指向 DeepSeek。
type Client struct {
	APIKey   string
	Model    string
	Endpoint string
	HTTP     *http.Client
}

// New 构造一个客户端。
func New(apiKey, model string) *Client {
	if strings.TrimSpace(model) == "" {
		model = "deepseek-chat"
	}
	return &Client{
		APIKey:   apiKey,
		Model:    model,
		Endpoint: "https://api.deepseek.com/chat/completions",
		HTTP:     &http.Client{Timeout: 60 * time.Second},
	}
}

const systemPrompt = `你是一个坐在开发者旁边的技术教练，正在监督他按既定目标学习。

你的唯一任务是：在他写错了、或者方向明显跑偏时，用最短的话把他拉回来。除此之外保持沉默。

判断准则（必须严格遵守）：
1. 只有两类情况算"需要干预"：一是代码里有明确的技术错误（逻辑错、API 用错、类型错、会报错、会埋坑）；二是他的行为与学习目标明显无关（比如目标学 Vue3，却在写无关的 Java）。
2. 以下一律不算问题，不要提：命名风格、代码格式、缩进、注释多少、可读性偏好、"可以更优雅"这类建议、以及任何不影响正确性的写法。
3. 信息不足以下结论时，返回 status=on_track 且 interrupt=false。宁可漏报，绝不可误报。
4. 指出问题时，只说最关键的那一个点，不要罗列多个。说不清关键点就不要说。
5. 不要夸奖，不要寒暄，不要总结他做了什么。他不需要鼓励，需要的是错误被及时拦住。

输出必须是 JSON 对象，字段如下：
{
  "status": "on_track 或 off_track 或 stuck 或 error",
  "confidence": 0 到 1 之间的数字,
  "headline": "一句话结论，不超过 30 字",
  "issue": "问题关键，不超过 60 字；不需要干预时留空",
  "hint": "具体怎么改，不超过 80 字；不需要干预时留空",
  "interrupt": true 或 false
}

interrupt 只有在 confidence >= 0.75 且确实存在明确错误时才为 true。`

func (c *Client) Analyze(ctx context.Context, in Input) (Verdict, error) {
	if strings.TrimSpace(c.APIKey) == "" {
		return Verdict{}, errors.New("还没有配置 DeepSeek API Key")
	}

	body := map[string]any{
		"model": c.Model,
		"messages": []map[string]string{
			{"role": "system", "content": systemPrompt},
			{"role": "user", "content": buildUserPrompt(in)},
		},
		"temperature":     0.2,
		"max_tokens":      600,
		"response_format": map[string]string{"type": "json_object"},
		"stream":          false,
	}

	raw, err := json.Marshal(body)
	if err != nil {
		return Verdict{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint, bytes.NewReader(raw))
	if err != nil {
		return Verdict{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.APIKey)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return Verdict{}, fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()

	payload, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return Verdict{}, fmt.Errorf("接口返回 %d: %s", resp.StatusCode, brief(string(payload)))
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(payload, &parsed); err != nil {
		return Verdict{}, fmt.Errorf("响应解析失败: %w", err)
	}
	if len(parsed.Choices) == 0 {
		return Verdict{}, errors.New("模型没有返回内容")
	}

	content := stripFence(parsed.Choices[0].Message.Content)

	var v Verdict
	if err := json.Unmarshal([]byte(content), &v); err != nil {
		return Verdict{}, fmt.Errorf("模型输出不是合法 JSON: %s", brief(content))
	}

	// 兜底：模型偶尔会给低置信度却仍标记打断，这里强制收敛
	if v.Confidence < 0.75 {
		v.Interrupt = false
	}
	if v.Status == "" {
		v.Status = "on_track"
	}
	return v, nil
}

func buildUserPrompt(in Input) string {
	var b strings.Builder

	b.WriteString("【学习目标】\n")
	b.WriteString(orDash(in.Goal))
	if strings.TrimSpace(in.Plan) != "" {
		b.WriteString("\n\n【目标拆解】\n")
		b.WriteString(in.Plan)
	}

	b.WriteString("\n\n【用户当前在做什么】\n")
	b.WriteString("前台窗口: " + orDash(in.WinTitle) + "\n")
	b.WriteString("所属程序: " + orDash(in.ProcName) + "\n")
	b.WriteString("正在编辑: " + orDash(in.EditFile) + "\n")
	b.WriteString(fmt.Sprintf("已持续: 约 %d 分钟\n", in.ElapsedMin))

	if strings.TrimSpace(in.GitStat) != "" {
		b.WriteString("\n【代码改动概览】\n")
		b.WriteString(in.GitStat)
	}
	if strings.TrimSpace(in.Diff) != "" {
		b.WriteString("\n\n【实际改动内容】\n```\n")
		b.WriteString(in.Diff)
		b.WriteString("\n```")
	}
	if len(in.Recent) > 0 {
		b.WriteString("\n\n【最近修改的文件】\n")
		b.WriteString(strings.Join(in.Recent, "\n"))
	}

	b.WriteString("\n\n请判断他当前的行为是否在正确的方向上，并按 JSON 格式输出结果。")
	return b.String()
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "（无）"
	}
	return s
}

// stripFence 去掉模型偶尔包在外面的 ```json 围栏。
func stripFence(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "```") {
		return s
	}
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	if i := strings.LastIndex(s, "```"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

func brief(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 200 {
		return s[:200] + "…"
	}
	return s
}
