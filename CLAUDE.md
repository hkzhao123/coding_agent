# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

This is a **simplified Claude Code harness** implemented in Go. The goal is to deeply understand the core mechanisms of Claude Code's harness (Query Loop, tool calling, permission checking, context management, concurrency strategy) by building it from scratch using Go's standard library only.

The agent runs as an interactive command-line program (similar to Claude Code's TUI), supports multi-turn conversations, and can execute tools (Read, Edit, Write, Bash) on behalf of the user by calling the Anthropic API.

> **Phase 1 (Current)**: DeepSeek API HTTP client implemented as a foundation. The project uses `deepseek-v4-pro` model via raw `net/http` with OpenAI-compatible format. See `internal/deepseek/` for the implementation.

## Architecture

### Project Structure

```
code_agent/
├── cmd/
│   └── main.go                  # Entry point: interactive CLI loop, reads stdin and calls DeepSeek API
├── internal/
│   ├── config/                  # Configuration loading (Phase 1)
│   │   ├── config.go            # YAML config loader with defaults
│   │   └── types.go             # Config / ModelConfig / PromptConfig structs
│   ├── deepseek/                # DeepSeek API client (Phase 1)
│   │   ├── client.go            # net/http client wrapping DeepSeek API calls
│   │   └── types.go             # OpenAI-compatible request/response structs
│   ├── api/                     # Anthropic API client (Phase 2, TODO)
│   │   ├── client.go            # net/http client wrapping Anthropic API calls
│   │   ├── types.go             # Request/response structs (Message, ContentBlock, ToolUse, etc.)
│   │   └── stream.go            # SSE (Server-Sent Events) streaming response parser
│   ├── harness/
│   │   ├── loop.go              # Query Loop: core execution loop
│   │   ├── context.go           # Conversation context management (message history, system prompt)
│   │   └── permission.go        # Permission checking (read ops auto-approve, write ops require confirmation)
│   ├── tools/
│   │   ├── registry.go          # Tool registry managing all tool registration and lookup
│   │   ├── read.go              # Read tool: read file content
│   │   ├── edit.go              # Edit tool: edit file via old_string/new_string replacement
│   │   ├── write.go             # Write tool: write/overwrite a file
│   │   └── bash.go              # Bash tool: execute shell commands
│   └── ui/
│       └── terminal.go          # Terminal interaction: read user input, print streaming output, confirmation dialog
├── config.yaml                  # Runtime configuration (model + prompt + tools with XML protocol)
├── go.mod
└── CLAUDE.md
```

### Core Design Decisions

| Decision | Choice |
|----------|--------|
| API interaction | Raw `net/http` (no SDK) to fully understand the protocol |
| Interaction mode | Interactive CLI (like Claude Code TUI), multi-turn input with streaming output |
| Tools | Read, Edit, Write, Bash (core 4) |
| API Key | Environment variable `ANTHROPIC_API_KEY` (Anthropic) / `DEEPSEEK_API_KEY` (DeepSeek) |
| Configuration | `config.yaml` — model + prompt settings, loaded at startup |
| Terminal input | `github.com/chzyer/readline` — line editing, history, CJK/emoji support |
| Logging | `github.com/bytedance/gopkg/util/logger` — levels: Trace/Debug/Info/Notice/Warn/Error/Fatal |
| Concurrency | Simplified: all tools execute serially |

### DeepSeek API Integration (Phase 1)

DeepSeek API is fully OpenAI-compatible. The base URL is `https://api.deepseek.com`.

**Key endpoints:**

| Endpoint | Method | Description |
|----------|--------|-------------|
| `/chat/completions` | POST | Chat and reasoning |
| `/models` | GET | List available models |
| `/user/balance` | GET | Check account balance |

**Request format (OpenAI-compatible):**

```json
{
  "model": "deepseek-v4-pro",
  "messages": [
    {"role": "system", "content": "You are a helpful assistant."},
    {"role": "user", "content": "Hello!"}
  ],
  "stream": false,
  "max_tokens": 4096,
  "temperature": 0.7
}
```

**Headers:**
- `Authorization: Bearer <DEEPSEEK_API_KEY>`
- `Content-Type: application/json`
- `Accept: application/json`

**2026 Model Updates (V4 Preview, 2026-04-24):**
- `deepseek-v4-pro`: Full capability, 1M context window
- `deepseek-v4-flash`: Faster variant, 1M context window
- Old model names (`deepseek-chat`, `deepseek-reasoner`) auto-routed, deprecated after 2026-07-24

### Interactive Loop (Phase 1 — cmd/main.go)

Current implementation is a simplified interactive CLI in `cmd/main.go`:

```
Start → Load config.yaml (model + prompt + tools + tools_template)
    ↓
Read current working directory (os.Getwd)
    ↓
Render system prompt (Go text/template) with {WorkspacePath: cwd}
    ↓
Compile tools_template (Go text/template) → render with tools list
    ↓
Initialize conversation history:
      message[0] = rendered system prompt
      message[1] = rendered tools description (if tools configured)
    ↓
Initialize readline terminal (chzyer/readline)
    ↓
Print prompt "> " via readline
    ↓
Read user input via readline.Readline()
    ↓
"exit" / "quit"? → Exit program (Close readline)
    ↓
Append user message to history
    ↓
Call DeepSeek API (non-streaming, model + prompt + tools from config)
    ↓
Print assistant response
    ↓
Append assistant message to history (multi-turn context)
    ↓
Loop back to "Print prompt"
```

### Query Loop Flow (Phase 2 — harness/loop.go, TODO)

The core of the harness is the `QueryLoop()` in `harness/loop.go`:

```
User input → Assemble context (system prompt + history)
    ↓
Call Claude API (streaming SSE)
    ↓
Parse response stream:
  - text_delta → print to terminal in real-time
  - tool_use → accumulate parameters, wait for completion
    ↓
Response ends:
  - No tool_use → round ends, wait for new user input
  - Has tool_use → enter tool execution phase
    ↓
Permission check + execute tools
    ↓
Tool results added as new messages to context
    ↓
Loop back to "Call Claude API"
```

### Key Components

**Config (`internal/config/`) — Phase 1**

- `types.go`: `Config`, `ModelConfig`, `PromptConfig`, `ToolConfig` structs
  - `ModelConfig`: provider, name, base_url, max_tokens, temperature
  - `PromptConfig`: system prompt, tools_template (Go text/template source)
  - `ToolConfig`: name, description, input_param, output_param (each tool defined in config)
- `config.go`: `Load(path)` reads `config.yaml` and applies defaults for missing fields
  - Falls back to a built-in default template when `prompt.tools_template` is empty

**DeepSeek API Client (`internal/deepseek/`) — Phase 1**

- `client.go`: `Client` struct with `Chat(req ChatRequest)` returning `(*ChatResponse, error)`
  - `NewClient()`: reads `DEEPSEEK_API_KEY` from environment, uses default BaseURL
  - `NewClientWithURL(baseURL)`: allows custom base URL from config
  - Uses raw `net/http` with 60s timeout
- `types.go`: OpenAI-compatible structs — `ChatRequest`, `Message`, `ChatResponse`, `Choice`, `Usage`

**Anthropic API Client (`internal/api/`) — Phase 2 (TODO)**
- `client.go`: `Client` struct with `StreamMessages(ctx, messages, tools)` returning `<-chan StreamEvent`
- `types.go`: Anthropic API structs — `Message`, `ContentBlock`, `ToolUseBlock`, `ToolResultBlock`, `Request`, `Response`, `StreamEvent`
- `stream.go`: SSE parser reading `data:` lines, parsing JSON events. Supported events: `message_start`, `content_block_start`, `content_block_delta`, `content_block_stop`, `message_delta`, `message_stop`

**Tool System (`internal/tools/`)**
- All tools implement the `Tool` interface: `Name()`, `Description()`, `InputSchema()`, `Execute(input)`, `IsReadOnly()`
- `read`: Read file with optional offset/limit. Auto-approved.
- `edit`: Exact `strings.Replace` of `old_string` with `new_string`. Requires confirmation.
- `write`: Write content to file (overwrite or create). Requires confirmation.
- `bash`: Execute shell command. Requires confirmation.

**Context Management (`internal/harness/context.go`)**
- `[]Message` slice for conversation history
- System prompt describing agent capabilities and available tools
- Methods: `AddUserMessage(text)`, `AddAssistantMessage(text, toolCalls)`, `AddToolResult(toolUseID, result)`
- Simplified: auto-clear history after 20 turns (no automatic compression)

**Permission Checking (`internal/harness/permission.go`)**
- Two-tier simplified check:
  - Read-only tools (Read) → auto-approve
  - Write tools (Edit/Write/Bash) → show operation details in terminal, ask user `y/n`

**Terminal UI (`internal/ui/terminal.go`)**

- `NewTerminal()`: creates a Terminal using `chzyer/readline`
- `NewTerminalWithConfig(prompt)`: creates a Terminal with a custom prompt
- `Print(text)`: writes text without newline (safe during readline active state)
- `Println(text)`: writes text with trailing newline
- `ReadInput(prompt)`: sets prompt, reads a line via readline, trims whitespace
  - Supports arrow keys, Home/End, backspace, multi-byte characters
  - History navigation with up/down arrows
- `Confirm(operation)`: displays operation details, asks `Approve? [y/N]:`, returns true if user enters `y`/`yes`
- `Close()`: releases readline resources and restores terminal state

## Build Commands

```bash
# Initialize Go module (first time only)
go mod init code_agent

# Build the binary
go build -o code_agent ./cmd/main.go

# Run directly (requires DEEPSEEK_API_KEY env var)
export DEEPSEEK_API_KEY=sk-xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx
go run ./cmd/main.go

# Format code
go fmt ./...

# Vet code
go vet ./...
```

## Key Technical Notes

### DeepSeek API

- **Base URL**: `https://api.deepseek.com`
- **Format**: OpenAI-compatible (`/chat/completions` endpoint)
- **Authentication**: `Authorization: Bearer <DEEPSEEK_API_KEY>` header
- **Key Models (2026)**: `deepseek-v4-pro` (full), `deepseek-v4-flash` (fast), both with 1M context
- **Streaming**: Set `stream: true` to receive SSE responses; current implementation uses non-streaming for simplicity
- **Docs**: https://api-docs.deepseek.com/zh-cn/

### Terminal Input (chzyer/readline)

The CLI uses `github.com/chzyer/readline` for terminal interaction:

- **Line editing**: arrow keys, Home/End, word navigation (Ctrl+←/→), C-a/C-e/C-k/C-u
- **History**: up/down arrows to navigate previous inputs, persisted to `.history` file
- **Multi-byte characters**: internally operates on `[]rune`, correctly handles CJK/emoji deletion
- **Terminal width awareness**: properly handles line wrapping and cursor positioning

**Why not `golang.org/x/term`?** `golang.org/x/term v0.8.0` has a `visualLength` function that counts every rune as width=1. CJK characters occupy 2 terminal columns, so backspace causes cursor miscalculation and display corruption. `chzyer/readline` handles rune width correctly.

**Why not standard `bufio.Reader`?** While cooked mode works for basic input, it lacks line editing (arrow keys, history), and raw-mode libraries provide a better interactive experience.

### Configuration (config.yaml)

```yaml
model:
  provider: deepseek
  name: deepseek-v4-flash
  base_url: https://api.deepseek.com
  max_tokens: 2048
  temperature: 0.7

prompt:
  # Go text/template for rendering the tools description
  # Available fields: {{.Name}}, {{.Description}}, {{.InputParam}}, {{.OutputParam}}
  tools_template: |
    <tools>
    {{range .}}
      <tool>
        <name>{{.Name}}</name>
        <description>{{.Description}}</description>
        ...
      </tool>
    {{end}}
    </tools>
    <tool_call_protocol>
    ...
    </tool_call_protocol>

  system: |
    You are a helpful AI assistant...
    <workspace>
      <path>{{.WorkspacePath}}</path>
      <type>directory</type>
      <description>Manba code execution and file operation workspace</description>
    </workspace>

tools:
  - name: read_file
    description: Read the content of a file at the given path.
    input_param: '{"path": "string"}'
    output_param: '{"content": "string", "error": "string"}'
  - name: write_file
    description: Write content to a file at the given path, overwriting if it exists.
    input_param: '{"path": "string", "content": "string"}'
    output_param: '{"success": "boolean", "error": "string"}'
```

- `model`, `prompt`, and `tools` are top-level categories (separate structs)
- System prompt (`prompt.system`) is a Go `text/template`; it is rendered at startup with runtime data (e.g. `{{.WorkspacePath}}`)
- Tools description (rendered via Go `text/template` from `prompt.tools_template`) is injected as the second message
- `prompt.tools_template` is a Go `text/template` source; if omitted, a built-in default template is used
- Missing fields fall back to sensible defaults in `config.Load()`

### Logging (github.com/bytedance/gopkg/util/logger)

The CLI logs every major step using `github.com/bytedance/gopkg/util/logger`:

**Startup phase (Info level):**
- `[Step N/9] Loading configuration...`
- `[Config] model=..., tools count=N`
- `[Client] DeepSeek client created`
- `[UI] Terminal initialized`
- `[Workspace] cwd=...`
- `[SystemPrompt] rendered`
- `[Tools] description rendered`
- `[History] initial messages built`

**Per-turn (Info level):**
- `[Turn N] Waiting for user input`
- `[Turn N] User input: "..."`
- `[History] appended user/assistant message, total messages=M`
- `[Request] model=..., message_count=M`
- `[DeepSeekClient] HTTP 200, elapsed=...`
- `[Response] id=..., usage={prompt=..., completion=..., total=...}`

**Debug level (for troubleshooting):**
- `[SystemPrompt] rendered: <full text>`
- `[Tools] description rendered: <full XML>`
- `[History] current messages: <JSON>`
- `[DeepSeekClient] request body size=... bytes`
- `[Response] content: <assistant reply>`

Logs are written to stderr with timestamps and file locations.

### Anthropic API (Phase 2, TODO)

- **SSE Streaming**: Anthropic's streaming protocol sends events via Server-Sent Events. Each event has `event:` and `data:` lines. The `data` contains JSON that must be parsed incrementally.
- **Tool Use JSON Accumulation**: In streaming mode, `tool_use` parameters arrive via multiple `input_json_delta` events. These must be accumulated and parsed as complete JSON before executing the tool.
- **Message Format**: Strictly follow Anthropic's `user`/`assistant` message format. `tool_use` and `tool_result` are embedded as content blocks within messages.
- **Anthropic API Version**: Use `anthropic-version: 2023-06-01` header. Model: `claude-sonnet-4-6` or `claude-sonnet-4-6`.
- **API Endpoint**: `https://api.anthropic.com/v1/messages`

## Verification Checklist

### Phase 1: DeepSeek API Client

1. `go build ./cmd/main.go` compiles without errors
2. `go vet ./...` passes without issues
3. Verify `config.yaml` exists and is parsed correctly — run with missing fields, verify defaults apply
4. Set `DEEPSEEK_API_KEY` and run `go run ./cmd/main.go` — verify interactive loop starts with `> ` prompt
5. Type a message including CJK characters, use backspace to delete — verify deletion works correctly (readline operates on runes)
6. Type a message, press Enter — verify API call succeeds and response is printed
7. Type a follow-up question — verify multi-turn context works (model remembers previous turn)
8. Edit `config.yaml` to change `prompt.system` — verify new system prompt is injected
9. Edit `config.yaml` to add/remove tools — verify tools description is injected after system prompt
10. Edit `config.yaml` system prompt to include `{{.WorkspacePath}}` — verify the current directory is injected at startup
11. Verify startup logs are printed: config loading, client creation, terminal init, workspace path, system prompt rendering, tools description, history building
12. Verify per-turn logs: user input, request building, API call timing, response metadata, message history updates
13. Type `exit` — verify program exits gracefully

### Phase 2: Full Harness (Anthropic API)

1. Basic chat: input a simple question, verify API call and streaming output works
2. Tool calling: ask the model to read a file, verify Read tool executes correctly
3. Multi-turn execution: ask the model to edit a file then run a test, verify Edit → Bash chain
4. Permission confirmation: verify write operations prompt for confirmation
