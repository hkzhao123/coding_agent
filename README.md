# Coding Agent

> 简化版 Claude Code harness 的 Go 实现 —— 从零理解 Query Loop、Tool Call、Agentic Loop 的核心机制。

仅依赖 Go 标准库 + 极少量第三方包（readline / yaml / logger），从头构建一个交互式 CLI agent，深度还原 Claude Code 的核心机制。

当前阶段：**Phase 1 完成**（DeepSeek 后端 + 完整 agentic loop + 工具系统）。Phase 2（Anthropic SSE）预留。

## 特性

- **Agentic Loop**：模型 ↔ 工具的内层循环，自动多轮对话直到模型停止调用工具
- **XML Tool Call**：基于 `<tool_call>` 协议（不依赖 OpenAI function calling），单次可并发多个
- **并行执行**：goroutine + WaitGroup 调度多个 tool_call
- **配置驱动**：4 个 prompt 模版（system / tools / tool_result / system_reminder）全在 `config.yaml`
- **轮次保险**：超过 `maxToolRounds=10` 时注入 `<system_reminder>` 强制收敛
- **日志友好**：所有日志写入 `code_agent.log`，含 tool params 便于 debug

## 项目结构

```
code_agent/
├── cmd/main.go                  # CLI 入口 + agentic 内层循环
├── internal/
│   ├── config/                  # config.yaml 解析 + 模版默认值
│   ├── deepseek/                # DeepSeek API HTTP 客户端 (net/http)
│   ├── log/                     # 文件日志（避免污染终端）
│   ├── tools/                   # 工具系统
│   │   ├── parser.go            # <tool_call> XML 解析
│   │   ├── exec.go              # bash 命令执行
│   │   ├── read.go              # read_file (nl -ba)
│   │   ├── write.go             # write_file (numbered-line content)
│   │   ├── registry.go          # 工具注册表
│   │   └── tools_test.go        # 单元/集成测试
│   └── ui/terminal.go           # chzyer/readline 终端封装
├── config.yaml                  # 模型 + prompt 模版 + tools
├── go.mod / go.sum
└── CLAUDE.md                    # 设计文档
```

## 快速开始

```bash
# 1. 准备环境变量
export DEEPSEEK_API_KEY=sk-xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx

# 2. 构建
go build -o code_agent ./cmd/main.go

# 3. 运行
./code_agent
# 或 dev: go run ./cmd/main.go
```

终端示例：
```
DeepSeek CLI (deepseek-v4-flash)
Type your message and press Enter. Type 'exit' or 'quit' to leave.

> 帮我读一下 config.yaml
use read_file tool
（模型基于文件内容回复 ...）
```

## 架构核心

### Agentic Loop（`cmd/main.go::agenticLoop`）

```
读 user 输入 → append 到 messages
   ↓
内层循环（最多 maxToolRounds=10 轮）：
   ├─ client.Chat(messages)
   ├─ tools.ParseToolCalls(content)
   ├─ 无 tool_call → return content（外层打印 final）
   └─ 有 tool_call:
       ├─ 终端 "use <tool> tool"
       ├─ 日志记录 params(JSON, 截断到 2KB)
       ├─ runToolsParallel (goroutine + WaitGroup)
       ├─ 渲染 tool_result_template → append user message
       └─ continue
   ↓
超出 maxToolRounds → 注入 system_reminder → 最后调一次 → 直接采用响应（杜绝死循环）
```

### Tool 协议

模型输出：
```xml
<tool_call>
<name>read_file</name>
<params>
{"path": "/tmp/foo.txt"}
</params>
</tool_call>
```

工具结果反馈：
```xml
<tool_result>
<name>read_file</name>
<output>
     1	hello
     2	world
</output>
</tool_result>
```

支持单次并发多个 `<tool_call>` 块。

### Tool 接口

每个工具是 "params → bash command" 的纯翻译器：

```go
type Tool interface {
    Name() string
    BashCommand(params map[string]any) (Command, error)
}
```

| 工具 | 翻译为 |
|------|-------|
| `read_file` | `nl -ba '<path>'` |
| `write_file` | `cat > '<path>'`（content 走 stdin） |

`write_file` 要求 content 是 nl 风格的带行号格式 —— 工具内部剥离行号后写入文件。这种 read/write 对称契约让模型可以"看着行号下笔"。

### 配置驱动的 Prompt

`config.yaml -> prompt`：

| 模版 | 用途 | 数据 |
|------|------|------|
| `system` | 主 system prompt（含 persona） | `{WorkspacePath}` |
| `tools_template` | 工具描述 + tool_call 协议说明 | `[]ToolConfig` |
| `tool_result_template` | 工具结果反馈格式 | `[]toolResultEntry{Name, Output, Error, Success}` |
| `system_reminder_template` | 达到最大轮次后的提醒 | `{MaxRounds}` |

模版用 Go `text/template`，缺省时 `internal/config/config.go` 中有 fallback 常量。

## 验证

```bash
go vet ./...
go build ./...
go test ./internal/tools/...
```

测试覆盖：
- XML 解析（单 / 多 / 容错混合自然语言）
- read/write roundtrip（用 read 输出喂 write，验证文件内容精确还原）
- 行号剥离的错误情况

## 日志

```
[Info] [Turn 1] User input: "..."
[Info] [Turn 1] Round 1 parsed 2 tool_call(s)
[Info] [Turn 1] Round 1 tool[0] read_file params={"path":"/tmp/foo"}
[Info] [Turn 1] Round 1 tool[0] read_file ok, output_size=156
[Info] [DeepSeekClient] HTTP 200, elapsed=1.2s
```

切到 DEBUG 级别可看到完整 messages JSON / 模版渲染结果 / bash 脚本。

## 设计取舍

| 决策 | 选择 | 原因 |
|------|------|------|
| HTTP 客户端 | 原生 `net/http`（无 SDK） | 完整理解协议 |
| 工具调用 | XML 协议（非 OpenAI function calling） | 通用、透明、跨模型 |
| 工具执行 | 翻译成 bash 命令 | 借力 POSIX 工具，零自研 |
| 并发 | tool_calls 并行 + 其它串行 | 简化，可控 |
| Terminal | `chzyer/readline` | CJK / emoji / 历史 / 行编辑 |
| 日志 | 重定向到 `code_agent.log` | 不污染交互终端 |

## 后续 Phase

- Phase 2：Anthropic API（SSE 流式响应、原生 tool_use 块）
- Phase 3：权限系统（read 自动通过 / write 需确认）
- Phase 4：Context 压缩（turns 累积时自动归并）

---

详细设计与 verification checklist 见 [CLAUDE.md](./CLAUDE.md)。
