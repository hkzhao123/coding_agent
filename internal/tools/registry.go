package tools

import "fmt"

// Registry 维护按名称索引的工具集合，并统一处理「翻译 -> 执行」流程。
//
// 工具实现专注于把 params 翻译成 bash Command，Registry 负责调用 RunBash
// 并把结果包装成 Result。这样 Tool 实现保持纯函数风格、易测、易扩展。
type Registry struct {
	tools map[string]Tool
}

// NewRegistry 创建并注册默认工具集（read_file / write_file）。
func NewRegistry() *Registry {
	r := &Registry{tools: make(map[string]Tool, 4)}
	r.Register(ReadFile{})
	r.Register(WriteFile{})
	return r
}

// Register 注册或替换一个工具。
func (r *Registry) Register(t Tool) {
	r.tools[t.Name()] = t
}

// Lookup 按名查找工具，未找到返回 (nil, false)。
func (r *Registry) Lookup(name string) (Tool, bool) {
	t, ok := r.tools[name]
	return t, ok
}

// Run 执行单个 ToolCall：查找工具 -> 翻译为 bash 命令 -> 执行。
func (r *Registry) Run(call ToolCall) Result {
	t, ok := r.Lookup(call.Name)
	if !ok {
		return Result{Error: fmt.Sprintf("unknown tool: %s", call.Name)}
	}

	cmd, err := t.BashCommand(call.Params)
	if err != nil {
		return Result{Error: err.Error()}
	}

	output, err := RunBash(cmd)
	if err != nil {
		return Result{Output: output, Error: err.Error()}
	}
	return Result{Output: output, Success: true}
}

// RunAll 串行执行多个 ToolCall，返回与输入顺序一致的结果切片。
//
// 简化设计：所有工具串行执行，不并发。后续若需并发，可在此加 goroutine。
func (r *Registry) RunAll(calls []ToolCall) []Result {
	out := make([]Result, len(calls))
	for i, c := range calls {
		out[i] = r.Run(c)
	}
	return out
}
