# StudyGuard · 学习监督

> 一个只在关键时刻开口的桌面学习监督工具。

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Platform](https://img.shields.io/badge/platform-Windows-blue.svg)](#已知限制)
[![Go](https://img.shields.io/badge/Go-1.24%2B-00ADD8.svg)](https://go.dev)
[![Wails](https://img.shields.io/badge/Wails-v2-red.svg)](https://wails.io)

---

## 这是什么

自学的时候最容易发生的不是「不会」，而是**跑偏了还不自知**——本想写一个接口，两小时后在调一个无关的样式；本想读懂一段源码，实际在漫无目的地翻文件。

StudyGuard 是一个常驻桌面的小工具。你告诉它「我这两小时要做什么」，它按固定间隔看一眼你正在做什么（当前窗口、正在编辑的文件、项目的 git 改动），判断你是否还在正确的路上。**只有当你写错了、或者明显跑偏、或者卡住不动时，它才会开口**。其余时间它完全沉默。

它不是帮你写代码的 AI 助手，恰恰相反——它不补全、不生成、不改你的代码。它只做一件事：在你偏离目标时把你拽回来。

技术栈是 Wails v2 + Go + Vue3，打包后**单文件约 11 MB，常驻内存 26 MB 左右**，不占资源也不打扰系统。

## 为什么不用现成的番茄钟 / 屏幕监控

| 方案 | 问题 |
|---|---|
| 番茄钟 | 只管时间，不知道你在做什么。"专注 25 分钟刷 B 站"它也照样计时 |
| 屏幕录制 / 截屏监控 | 能看到一切，包括你的聊天记录和密码框。隐私代价太大 |
| 通用 AI 助手 | 你不问它就不说，而跑偏的人恰恰**不知道自己该问** |

StudyGuard 走的是第三条路的反面：它主动看，但**只看代码和窗口标题**，不截图；它主动说，但**只在有把握时说**。

## 功能

- **定时监督**：每 N 分钟（默认 5 分钟）自动检查一次，无需手动触发
- **变化才调用**：代码和窗口都没变化时直接跳过，不浪费 API 费用
- **卡住检测**：连续多次毫无变化时，它会主动问一句「是不是卡住了」，而不是继续沉默
- **高置信才打断**：模型置信度低于阈值一律不弹窗，宁漏报不误报
- **判断留痕**：所有判断写入当日日志，可回溯「它为什么这么说」
- **自动置顶**：需要干预时窗口自动跳到最前，不会错过

## 下载

前往 [Releases](https://github.com/huanxiaa/study-guard/releases/latest) 下载最新的 `study-guard.exe`，双击即用，无需安装、无需运行时。

首次启动后需要填一个 DeepSeek API Key（[platform.deepseek.com](https://platform.deepseek.com) 申请），点「测试」验证连通性，通过后点「开始监督」。

## 使用

1. 填**学习目标**——必填，写得越具体判断越准
   - 好：`读完 ca4-report 的 SQL 拼接逻辑，搞清 CTE 里那个 CASE WHEN 分支为什么要这么写`
   - 差：`学习后端`
2. 选**监督的项目目录**——会读取该目录的 git 改动作为判断依据
3. 填 **DeepSeek API Key** 并点「测试」
4. 点「开始监督」

运行后它每 N 分钟做一次采集：

```
前台窗口标题  →  判断你是在 IDE 里还是别的窗口
正在编辑的文件  →  判断你聚焦在哪个模块
项目 git diff  →  判断你实际改了什么
        ↓
   内容无变化？ → 是：跳过，不调用模型
        ↓ 否
   发给 DeepSeek  →  返回结构化判断（是否跑偏 / 是否卡住 / 置信度）
        ↓
   置信度达标且确有问题 → 置顶窗口 + 弹出关键点
```

## 设计原则

这个工具最大的风险不是漏报，而是误报。一个每五分钟弹窗、一半是瞎猜的程序，活不过三天——而且用户关掉之后不会再有第二次机会。所以：

- **默认沉默**：只有置信度 ≥ 阈值且确实存在明确技术错误时才打断
- **不评论风格**：命名、格式、缩进、「可以写得更优雅」——这些一律不算问题
- **信息不足就不说**：看不到足够上下文时直接返回「正常」，不猜
- **宁漏不误**：宁可放过一个错误，也不制造一次无意义的中断

提示词里明确写死了禁止项，模型不会对你的代码品味发表意见。

## 隐私

这个工具需要看着你用电脑，所以边界必须说清楚。

**采集什么：**

- 前台窗口标题（如 `xxx.ts - project - Visual Studio Code`）
- 窗口所属进程名（如 `Code.exe`）
- 项目目录的 git 改动与最近修改的文件
- 正在编辑的文件名

**不采集什么：**

- 不截图、不录屏
- 不记录键盘鼠标
- 不读取项目目录以外的任何文件
- 不采集聊天窗口、浏览器页面的内容（只拿标题，判断你在不在工作状态）

**数据去哪：**

- 配置与日志存在 `%APPDATA%\StudyGuard\`，仅本机
- 唯一的外发请求是发往 `api.deepseek.com` 的对话请求，内容就是上面的采集结果
- 没有遥测、没有统计上报

> API Key 以明文存于 `config.json`。如果你会共享这台机器，请注意这一点。

## 成本

纯文本调用，单次约 1–3k token。按 5 分钟一次、一天 8 小时算，理论上限 96 次，但代码无变化时会跳过，实际调用通常只有三分之一。

DeepSeek 当前计价下，一天基本在几毛钱以内。

## 从源码构建

需要 Go 1.24+、Node 18+、[Wails CLI v2](https://wails.io/docs/gettingstarted/installation)。

```bash
git clone https://github.com/huanxiaa/study-guard.git
cd study-guard
wails build              # 产物在 build/bin/
```

开发调试：

```bash
wails dev                    # 热重载
go run ./tools/probe         # 采集探针：只验证窗口与代码采集，不调用 API、不花钱
go run ./tools/probe <目录>   # 指定要采集的项目目录
```

国内网络建议先设镜像：

```bash
export GOPROXY=https://goproxy.cn,direct
npm config set registry https://registry.npmmirror.com
```

## 代码结构

```
app.go                    暴露给前端的方法（Start/Stop/TestKey/GetStatus）
main.go                   程序入口
internal/win              活动窗口标题与进程名（Windows API）
internal/collector        代码采集：git diff 与最近修改文件
internal/coach            DeepSeek 调用、提示词与结果解析
internal/guard            定时监督主循环与限流逻辑
internal/store            配置与日志持久化
frontend/src/App.vue      界面（Vue3 + TS）
tools/probe               采集探针，不依赖 API
```

## 已知限制

- **只支持 Windows**：窗口采集依赖 user32/kernel32，macOS/Linux 需要另写实现
- **依赖 git**：只有在 git 仓库里才有完整的改动上下文；非 git 目录退化为「最近修改的文件清单」
- **上下文有上限**：diff 过大时只送尾部，超长文件只送末尾部分，复杂重构可能判断不准
- **判定质量取决于目标描述**：目标越含糊，模型越容易给出无效判断
- **没有托盘和开机自启**：目前需要手动启动，最小化到托盘、每日复盘汇总尚未实现

## 反馈

遇到问题、发现误判、想加功能，都请到 **[Issues](https://github.com/huanxiaa/study-guard/issues)** 提，这是唯一的反馈渠道。提之前建议先搜一下是否已经有人说过同样的问题。

提 Issue 时如果能附上这几点，会好判断很多：

- 你当时填的学习目标
- 它给出了什么判断（截图或日志里那一段）
- 你实际在做什么

### 觉得它太吵或太闷

- 误报多：把界面上的「打断阈值」调到 0.9，会安静很多
- 该说的时候不说：降到 0.6
- 如果调完仍不满意，把具体案例发到 Issues，这是改进提示词最有效的输入

## License

[MIT](LICENSE) © 2026 huanxiaa

你可以自由使用、修改、分发，包括商用，唯一要求是保留版权声明。
