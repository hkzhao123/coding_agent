package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// DefaultPath is the default configuration file path.
const DefaultPath = "config.yaml"

// defaultToolsTemplate is the built-in fallback template for rendering the
// tools description. It is compiled when the user does not supply a custom
// tools_template in config.yaml.
//
// Fragments containing backticks are spliced via regular string literals
// because backticks cannot appear inside Go raw string literals.
const defaultToolsTemplate = `<tools>
{{range .}}
  <tool>
    <name>{{.Name}}</name>
    <description>{{.Description}}</description>{{if .InputParam}}
    <input_param>{{.InputParam}}</input_param>{{end}}{{if .OutputParam}}
    <output_param>{{.OutputParam}}</output_param>{{end}}
  </tool>
{{end}}
</tools>

<tool_call_protocol>
# 📡 Tool Call 输出协议

## 核心规则
- **判定需要调用工具时，只输出 XML，禁止附带任何其他文本**
- **无需调用工具时，按正常人设风格直接回复**
- **单次可并行调用多个工具，每个工具独立一个 ` + "`<tool_call>`" + ` 标签**

## 输出格式
` + "```xml\n" + `<tool_call>
<name>{tool_name}</name>
<params>
{json_params}
</params>
</tool_call>
` + "```" + `
</tool_call_protocol>`

// defaultToolResultTemplate is the fallback template used by the harness to
// wrap parallel tool execution results into a single user message.
//
// 模版接收 []ToolResultEntry（含 Name / Output / Error / Success），输出
// 与 <tool_call> 对称的 <tool_result> XML 块，便于模型理解。
const defaultToolResultTemplate = `Tool execution results:
{{range .}}<tool_result>
<name>{{.Name}}</name>{{if .Error}}
<error>{{.Error}}</error>{{end}}{{if .Output}}
<output>
{{.Output}}</output>{{end}}
</tool_result>
{{end}}`

// defaultSystemReminderTemplate is injected as a user message after the
// agentic loop hits maxToolRounds. Data: {MaxRounds int}.
const defaultSystemReminderTemplate = `<system_reminder>
工具调用轮次已达上限（{{.MaxRounds}}）。
请停止继续输出 <tool_call>，基于已收集的信息直接给出你最有把握的最终答案，
仅以纯文本形式回复，不要再调用任何工具。
</system_reminder>`

// Load reads the configuration from a YAML file.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config file %q: %w", path, err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config file %q: %w", path, err)
	}

	// Apply defaults where missing
	if cfg.Model.Provider == "" {
		cfg.Model.Provider = "deepseek"
	}
	if cfg.Model.Name == "" {
		cfg.Model.Name = "deepseek-v4-flash"
	}
	if cfg.Model.BaseURL == "" {
		cfg.Model.BaseURL = "https://api.deepseek.com"
	}
	if cfg.Model.MaxTokens == 0 {
		cfg.Model.MaxTokens = 2048
	}
	if cfg.Model.Temperature == 0 {
		cfg.Model.Temperature = 0.7
	}
	if cfg.Prompt.ToolsTemplate == "" {
		cfg.Prompt.ToolsTemplate = defaultToolsTemplate
	}
	if cfg.Prompt.ToolResultTemplate == "" {
		cfg.Prompt.ToolResultTemplate = defaultToolResultTemplate
	}
	if cfg.Prompt.SystemReminderTemplate == "" {
		cfg.Prompt.SystemReminderTemplate = defaultSystemReminderTemplate
	}

	return &cfg, nil
}
