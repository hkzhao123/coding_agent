// main implements an interactive CLI with config-driven setup and an
// agentic inner loop that drives tool calling.
//
// On each user turn:
//  1. Append user input to history.
//  2. Enter the agentic loop:
//     - Call DeepSeek API.
//     - Parse <tool_call> blocks from the response.
//     - If none: print the response to terminal and exit the loop.
//     - If any: print "use <tool> tool" to terminal, run tools in parallel,
//     feed <tool_result> blocks back as a user message, and re-call the API.
//  3. Capped by maxToolRounds to avoid runaway tool calling.
//
// Uses chzyer/readline for terminal interaction (line editing, history, CJK).
//
// Usage:
//
//	export DEEPSEEK_API_KEY=sk-xxxxxxxx
//	go run ./cmd/main.go
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"text/template"

	"github.com/bytedance/gopkg/util/logger"

	"code_agent/internal/config"
	"code_agent/internal/deepseek"
	applog "code_agent/internal/log"
	"code_agent/internal/tools"
	"code_agent/internal/ui"
)

// maxToolRounds caps the inner agentic loop. After this many rounds without
// the model producing a tool-call-free response, the loop yields control
// back to the user with a synthetic message.
const maxToolRounds = 10

// systemPromptData is the data passed to the system prompt template.
type systemPromptData struct {
	WorkspacePath string
}

// toolResultEntry is the per-row data passed to tool_result_template.
// Output is normalized to always end with a trailing newline so that
// templates can write `<output>\n{{.Output}}</output>` and the closing
// tag always lands on a fresh line.
type toolResultEntry struct {
	Name    string
	Output  string
	Error   string
	Success bool
}

// systemReminderData is the data passed to the system_reminder_template.
type systemReminderData struct {
	MaxRounds int
}

// renderTemplate is the shared text/template renderer used by every
// configurable prompt (system / tools / tool_result / system_reminder).
func renderTemplate(name, tmplSrc string, data any) (string, error) {
	tmpl, err := template.New(name).Parse(tmplSrc)
	if err != nil {
		return "", fmt.Errorf("parse %s template: %w", name, err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("execute %s template: %w", name, err)
	}
	return buf.String(), nil
}

// renderSystemPrompt renders the system prompt template with runtime data.
func renderSystemPrompt(tmplSrc string, data systemPromptData) (string, error) {
	return renderTemplate("system", tmplSrc, data)
}

// buildToolsDescription compiles the tools description using the template
// provided in config.yaml. The template is parsed each time so that the user
// can edit config.yaml and see changes on the next restart.
func buildToolsDescription(tmplSrc string, toolCfgs []config.ToolConfig) (string, error) {
	return renderTemplate("tools", tmplSrc, toolCfgs)
}

// formatMessages pretty-prints the message slice as JSON for logging.
func formatMessages(msgs []deepseek.Message) string {
	b, err := json.MarshalIndent(msgs, "", "  ")
	if err != nil {
		return "[failed to marshal messages]"
	}
	return string(b)
}

// paramsLogLimit 是单条 tool_call 参数日志的最大字节数。
// 超过则截断并加 "...(truncated, total=N)" 标记，避免 write_file 等
// 携带大 content 的调用撑爆日志文件。
const paramsLogLimit = 2048

// summarizeParams 把 ToolCall.Params 序列化为 JSON 字符串，超长则截断。
// 用于 INFO 级别的 debug 日志。Marshal 失败时返回占位串。
func summarizeParams(params map[string]any) string {
	b, err := json.Marshal(params)
	if err != nil {
		return fmt.Sprintf("[marshal failed: %v]", err)
	}
	if len(b) <= paramsLogLimit {
		return string(b)
	}
	return fmt.Sprintf("%s...(truncated, total=%d)", b[:paramsLogLimit], len(b))
}

// runToolsParallel executes calls concurrently via goroutines, preserving
// input order in the returned results.
//
// 每个 tool_call 独立一个 goroutine；用 sync.WaitGroup 等齐再返回。
// 工具之间无共享状态，并发安全。
func runToolsParallel(reg *tools.Registry, calls []tools.ToolCall) []tools.Result {
	results := make([]tools.Result, len(calls))
	var wg sync.WaitGroup
	for i, c := range calls {
		wg.Add(1)
		go func(idx int, call tools.ToolCall) {
			defer wg.Done()
			results[idx] = reg.Run(call)
		}(i, c)
	}
	wg.Wait()
	return results
}

// buildToolFeedback renders the configured tool_result_template against the
// list of (call, result) pairs, producing a single user message fed back to
// the model on the next round.
func buildToolFeedback(tmplSrc string, calls []tools.ToolCall, results []tools.Result) (string, error) {
	entries := make([]toolResultEntry, len(results))
	for i, r := range results {
		out := r.Output
		if out != "" && !strings.HasSuffix(out, "\n") {
			out += "\n"
		}
		entries[i] = toolResultEntry{
			Name:    calls[i].Name,
			Output:  out,
			Error:   r.Error,
			Success: r.Success,
		}
	}
	return renderTemplate("tool_result", tmplSrc, entries)
}

// agenticLoop runs the inner "call model -> parse -> dispatch tools" cycle
// until the model emits a tool-call-free response.
//
// Side effects:
//   - Prints "use <tool> tool" to the terminal each round so the user can
//     observe progress while the agent is "thinking".
//   - Does NOT print the final response — the caller is responsible.
//
// Returns the final assistant content (printable to terminal) and the
// updated message history. Errors propagate up; on parse failure the
// loop self-heals by feeding the error back to the model.
func agenticLoop(
	client *deepseek.Client,
	reg *tools.Registry,
	cfg *config.Config,
	term *ui.Terminal,
	messages []deepseek.Message,
	turn int,
) (string, []deepseek.Message, error) {
	for round := 1; round <= maxToolRounds; round++ {
		logger.Infof("[Turn %d] Inner round %d, message_count=%d", turn, round, len(messages))

		req := deepseek.ChatRequest{
			Model:       cfg.Model.Name,
			Messages:    messages,
			MaxTokens:   cfg.Model.MaxTokens,
			Temperature: cfg.Model.Temperature,
			Stream:      false,
		}
		logger.Debugf("[Turn %d] Round %d request: model=%s, max_tokens=%d, message_count=%d",
			turn, round, req.Model, req.MaxTokens, len(req.Messages))

		resp, err := client.Chat(req)
		if err != nil {
			return "", messages, fmt.Errorf("call API: %w", err)
		}
		if len(resp.Choices) == 0 {
			return "", messages, fmt.Errorf("no choices in response")
		}

		content := resp.Choices[0].Message.Content
		logger.Infof("[Turn %d] Round %d response: id=%s, finish_reason=%s, usage={prompt=%d, completion=%d, total=%d}",
			turn, round, resp.ID, resp.Choices[0].FinishReason,
			resp.Usage.PromptTokens, resp.Usage.CompletionTokens, resp.Usage.TotalTokens)
		logger.Debugf("[Turn %d] Round %d content:\n%s", turn, round, content)

		// 模型的本轮输出原样保留到 history（含可能的 tool_call XML）
		messages = append(messages, deepseek.Message{Role: "assistant", Content: content})

		calls, err := tools.ParseToolCalls(content)
		if err != nil {
			// 解析失败：把错误回灌给模型，让它按协议重试
			logger.Warnf("[Turn %d] Round %d tool_call parse failed: %v", turn, round, err)
			errMsg := fmt.Sprintf("<error>tool_call parse failed: %v. Please reply again following the tool_call XML protocol.</error>", err)
			messages = append(messages, deepseek.Message{Role: "user", Content: errMsg})
			continue
		}

		if len(calls) == 0 {
			// 无 tool_call：本轮终结，把最终内容返回给上层打印
			logger.Infof("[Turn %d] Round %d no tool_call, returning final content", turn, round)
			return content, messages, nil
		}

		// 有 tool_call：日志里打印每个 call 的输入参数（INFO 级别便于 debug），
		// 终端用一行 "use <tool> tool" 提示用户进度。params 序列化为 JSON 后
		// 截断到 2KB，避免 write_file 这类大 content 撑爆日志。
		logger.Infof("[Turn %d] Round %d parsed %d tool_call(s)", turn, round, len(calls))
		for i, c := range calls {
			logger.Infof("[Turn %d] Round %d tool[%d] %s params=%s",
				turn, round, i, c.Name, summarizeParams(c.Params))
			term.Println(fmt.Sprintf("use %s tool", c.Name))
		}

		// 并行执行
		results := runToolsParallel(reg, calls)
		for i, r := range results {
			if r.Error != "" {
				logger.Warnf("[Turn %d] Round %d tool[%d] %s error: %s", turn, round, i, calls[i].Name, r.Error)
			} else {
				logger.Infof("[Turn %d] Round %d tool[%d] %s ok, output_size=%d", turn, round, i, calls[i].Name, len(r.Output))
			}
		}

		// 把工具结果作为 user message 拼接进 history
		feedback, err := buildToolFeedback(cfg.Prompt.ToolResultTemplate, calls, results)
		if err != nil {
			return "", messages, fmt.Errorf("build tool feedback: %w", err)
		}
		logger.Debugf("[Turn %d] Round %d feedback:\n%s", turn, round, feedback)
		messages = append(messages, deepseek.Message{Role: "user", Content: feedback})
	}

	// 达到最大轮数：注入 system_reminder，再请求模型最后一次给出文本结论。
	// 此次响应不再二次解析 tool_call —— 即便模型仍输出 XML，也直接当文本回显，
	// 杜绝无限调用。
	logger.Warnf("[Turn %d] Reached max tool rounds (%d), injecting system_reminder", turn, maxToolRounds)
	reminder, err := renderTemplate("system_reminder", cfg.Prompt.SystemReminderTemplate, systemReminderData{MaxRounds: maxToolRounds})
	if err != nil {
		return "", messages, fmt.Errorf("render system_reminder: %w", err)
	}
	logger.Debugf("[Turn %d] system_reminder content:\n%s", turn, reminder)
	messages = append(messages, deepseek.Message{Role: "user", Content: reminder})

	finalReq := deepseek.ChatRequest{
		Model:       cfg.Model.Name,
		Messages:    messages,
		MaxTokens:   cfg.Model.MaxTokens,
		Temperature: cfg.Model.Temperature,
		Stream:      false,
	}
	finalResp, err := client.Chat(finalReq)
	if err != nil {
		return "", messages, fmt.Errorf("final call after reminder: %w", err)
	}
	if len(finalResp.Choices) == 0 {
		return "", messages, fmt.Errorf("no choices in final response")
	}
	final := finalResp.Choices[0].Message.Content
	messages = append(messages, deepseek.Message{Role: "assistant", Content: final})
	logger.Infof("[Turn %d] Final response after reminder: id=%s, finish_reason=%s, usage={prompt=%d, completion=%d, total=%d}",
		turn, finalResp.ID, finalResp.Choices[0].FinishReason,
		finalResp.Usage.PromptTokens, finalResp.Usage.CompletionTokens, finalResp.Usage.TotalTokens)
	return final, messages, nil
}

func main() {
	// 0. Redirect logs to file so they don't interfere with terminal interaction
	if err := applog.RedirectToFile("code_agent.log"); err != nil {
		fmt.Fprintf(os.Stderr, "failed to open log file: %v\n", err)
		os.Exit(1)
	}

	// 1. Load configuration
	logger.Info("[Step 1/9] Loading configuration from config.yaml")
	cfg, err := config.Load(config.DefaultPath)
	if err != nil {
		logger.Fatalf("failed to load config: %v", err)
	}
	logger.Infof("[Config] model=%s, provider=%s, base_url=%s, max_tokens=%d, temperature=%.1f",
		cfg.Model.Name, cfg.Model.Provider, cfg.Model.BaseURL, cfg.Model.MaxTokens, cfg.Model.Temperature)
	logger.Infof("[Config] tools count=%d", len(cfg.Tools))
	for i, t := range cfg.Tools {
		logger.Infof("[Config] tool[%d] name=%s", i, t.Name)
	}

	// 2. Create client from config (uses DEEPSEEK_API_KEY env)
	logger.Info("[Step 2/9] Creating DeepSeek API client")
	client, err := deepseek.NewClientWithURL(cfg.Model.BaseURL)
	if err != nil {
		logger.Fatalf("failed to create client: %v", err)
	}
	logger.Info("[Client] DeepSeek client created successfully")

	// 3. Initialize UI (chzyer/readline)
	logger.Info("[Step 3/9] Initializing terminal UI")
	term, err := ui.NewTerminal()
	if err != nil {
		logger.Fatalf("failed to init terminal: %v", err)
	}
	defer term.Close()
	logger.Info("[UI] Terminal initialized successfully")

	// 4. Read current working directory for template injection
	logger.Info("[Step 4/9] Reading current working directory")
	cwd, err := os.Getwd()
	if err != nil {
		logger.Fatalf("failed to get working directory: %v", err)
	}
	logger.Infof("[Workspace] cwd=%s", cwd)

	// 5. Render system prompt with workspace path
	logger.Info("[Step 5/9] Rendering system prompt template")
	systemPrompt, err := renderSystemPrompt(cfg.Prompt.System, systemPromptData{WorkspacePath: cwd})
	if err != nil {
		logger.Fatalf("failed to render system prompt: %v", err)
	}
	logger.Debugf("[SystemPrompt] rendered:\n%s", systemPrompt)

	// 6. Initialize conversation history with system prompt + tools description
	logger.Info("[Step 6/9] Building conversation history")
	messages := []deepseek.Message{
		{Role: "system", Content: systemPrompt},
	}
	logger.Infof("[History] message[0] role=%s", messages[0].Role)

	// Inject tools description as the message right after system prompt
	if len(cfg.Tools) > 0 {
		logger.Info("[Tools] Building tools description from template")
		desc, err := buildToolsDescription(cfg.Prompt.ToolsTemplate, cfg.Tools)
		if err != nil {
			logger.Fatalf("failed to build tools description: %v", err)
		}
		logger.Debugf("[Tools] description rendered:\n%s", desc)
		messages = append(messages, deepseek.Message{
			Role:    "user",
			Content: desc,
		})
		logger.Infof("[History] message[1] role=%s (tools description)", messages[1].Role)
	} else {
		logger.Info("[Tools] No tools configured, skipping tools description injection")
	}

	logger.Debugf("[History] initial messages:\n%s", formatMessages(messages))

	// 7. Initialize tool registry (read_file, write_file)
	logger.Info("[Step 7/9] Initializing tool registry")
	toolReg := tools.NewRegistry()
	logger.Info("[Tools] Registry initialized")

	term.Println("DeepSeek CLI (" + cfg.Model.Name + ")")
	term.Println("Type your message and press Enter. Type 'exit' or 'quit' to leave.")
	term.Println("")

	// 8. Interactive loop
	logger.Info("[Step 8/9] Entering interactive loop")
	turn := 0
	for {
		turn++
		logger.Infof("[Turn %d] Waiting for user input", turn)

		input, err := term.ReadInput("> ")
		if err != nil {
			if err == io.EOF {
				logger.Info("[Turn] EOF received, exiting")
				term.Println("Goodbye!")
			} else {
				logger.Errorf("[Turn] ReadInput error: %v", err)
				term.Println("Error: " + err.Error())
			}
			return
		}
		logger.Infof("[Turn %d] User input: %q", turn, input)

		// Exit commands
		if input == "exit" || input == "quit" {
			logger.Infof("[Turn %d] Exit command received", turn)
			term.Println("Goodbye!")
			return
		}

		if input == "" {
			logger.Info("[Turn] Empty input, skipping")
			continue
		}

		// Append user message to history
		messages = append(messages, deepseek.Message{Role: "user", Content: input})
		logger.Infof("[History] appended user message, total messages=%d", len(messages))
		logger.Debugf("[History] current messages:\n%s", formatMessages(messages))

		// Run the agentic loop: model <-> tools, until model stops calling tools.
		final, updated, err := agenticLoop(client, toolReg, cfg, term, messages, turn)
		if err != nil {
			logger.Errorf("[Turn %d] agentic loop failed: %v", turn, err)
			term.Println("Error: " + err.Error())
			// 回滚刚追加的 user message,让用户可重新输入
			messages = messages[:len(messages)-1]
			logger.Info("[History] rolled back last user message")
			continue
		}
		messages = updated

		// Print final assistant content (the only output that reaches the terminal)
		if final != "" {
			term.Println("")
			term.Println(final)
			term.Println("")
		}
		logger.Infof("[Turn %d] Final messages count=%d", turn, len(messages))
	}
}
