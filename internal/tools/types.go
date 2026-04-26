// Package tools implements XML-based tool calling for the agent.
//
// Pipeline: model emits <tool_call> XML blocks -> ParseToolCalls extracts
// them -> Registry routes each call to its Tool implementation -> the Tool
// translates params into a bash Command -> RunBash executes it.
//
// Each Tool is therefore a thin "params -> bash command" translator; the
// heavy lifting (file reading via `nl`, file writing via `cat`) happens in
// the shell.
package tools

// ToolCall is a single parsed <tool_call> block.
type ToolCall struct {
	Name   string         // 工具名（与 Tool.Name() 对应）
	Params map[string]any // 解析自 <params>{json}</params>
}

// Result is the outcome of running a Tool.
//
// Either Output or Error (or both) may be populated. Success is true only
// when the bash command exited cleanly.
type Result struct {
	Output  string // 标准输出（含 stderr 拼接）
	Error   string // 错误描述；非空表示失败
	Success bool   // bash 命令是否成功退出
}

// Tool is the interface every concrete tool implements.
//
// Implementations should be stateless: BashCommand is called once per
// invocation and must derive everything it needs from params alone.
type Tool interface {
	// Name 返回工具名（与 <tool_call><name>... 对应）。
	Name() string
	// BashCommand 把 params 翻译为可执行的 bash Command；参数无效时返回 error。
	BashCommand(params map[string]any) (Command, error)
}
