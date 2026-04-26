// Package config provides configuration types and loading for the CLI.
package config

// Config is the root configuration structure.
type Config struct {
	Model  ModelConfig  `yaml:"model"`
	Prompt PromptConfig `yaml:"prompt"`
	Tools  []ToolConfig `yaml:"tools"`
}

// ToolConfig holds a single tool definition (name + description + params).
type ToolConfig struct {
	Name        string `yaml:"name"`         // Tool name, e.g. "read_file"
	Description string `yaml:"description"`  // Tool description for the model
	InputParam  string `yaml:"input_param"`  // JSON schema or description of input parameters
	OutputParam string `yaml:"output_param"` // JSON schema or description of output
}

// ModelConfig holds LLM model settings.
type ModelConfig struct {
	Provider    string  `yaml:"provider"`    // e.g. "deepseek"
	Name        string  `yaml:"name"`        // e.g. "deepseek-v4-flash"
	BaseURL     string  `yaml:"base_url"`    // e.g. "https://api.deepseek.com"
	MaxTokens   int     `yaml:"max_tokens"`  // e.g. 2048
	Temperature float64 `yaml:"temperature"` // e.g. 0.7
}

// PromptConfig holds prompt / system message settings.
type PromptConfig struct {
	System                 string `yaml:"system"`                   // The system prompt (meta-prompt)
	ToolsTemplate          string `yaml:"tools_template"`           // Go text/template for rendering tools description
	ToolResultTemplate     string `yaml:"tool_result_template"`     // Go text/template for rendering <tool_result> feedback messages
	SystemReminderTemplate string `yaml:"system_reminder_template"` // Go text/template for the <system_reminder> injected when max tool rounds reached
}
