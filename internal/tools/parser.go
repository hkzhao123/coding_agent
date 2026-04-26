package tools

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// XML 解析采用正则而非 encoding/xml：
//   - <params> 内部是 JSON，含有大量 {} " 等字符，易让标准 XML 解析器报错
//   - 模型输出常在 tool_call 之外夹杂自然语言，直接整体 Unmarshal 不可行
//
// 因此采用「先抓块、再分别取字段」的两段式策略。
var (
	toolCallPattern = regexp.MustCompile(`(?s)<tool_call>(.*?)</tool_call>`)
	namePattern     = regexp.MustCompile(`(?s)<name>(.*?)</name>`)
	paramsPattern   = regexp.MustCompile(`(?s)<params>(.*?)</params>`)
)

// ParseToolCalls 从 text 中提取所有 <tool_call>…</tool_call> 块并解析为 ToolCall。
//
// 没有任何匹配时返回 (nil, nil)。任意一个块解析失败立即返回错误，
// 错误信息携带块在文本中的序号（从 0 开始），便于排查。
func ParseToolCalls(text string) ([]ToolCall, error) {
	matches := toolCallPattern.FindAllStringSubmatch(text, -1)
	if len(matches) == 0 {
		return nil, nil
	}

	calls := make([]ToolCall, 0, len(matches))
	for i, m := range matches {
		block := m[1]

		nameMatch := namePattern.FindStringSubmatch(block)
		if len(nameMatch) < 2 {
			return nil, fmt.Errorf("tool_call[%d]: missing <name>", i)
		}
		name := strings.TrimSpace(nameMatch[1])
		if name == "" {
			return nil, fmt.Errorf("tool_call[%d]: empty <name>", i)
		}

		params := map[string]any{}
		if paramsMatch := paramsPattern.FindStringSubmatch(block); len(paramsMatch) >= 2 {
			raw := strings.TrimSpace(paramsMatch[1])
			if raw != "" {
				if err := json.Unmarshal([]byte(raw), &params); err != nil {
					return nil, fmt.Errorf("tool_call[%d] (%s): params JSON parse: %w", i, name, err)
				}
			}
		}

		calls = append(calls, ToolCall{Name: name, Params: params})
	}
	return calls, nil
}
