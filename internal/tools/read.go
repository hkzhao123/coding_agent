package tools

import (
	"fmt"

	"github.com/bytedance/gopkg/util/logger"
)

// ReadFile 实现 read_file 工具：通过 `nl -ba <path>` 输出带行号的文件内容。
//
// 选用 `nl -ba` 是因为：
//   - 行号便于模型在 write_file 时按行号定位
//   - -b a 让空行也参与编号，避免 read 与 write 行号错位
type ReadFile struct{}

// Name 实现 Tool 接口。
func (ReadFile) Name() string { return "read_file" }

// BashCommand 把 {"path": "..."} 翻译为 `nl -ba '<path>'`。
func (ReadFile) BashCommand(params map[string]any) (Command, error) {
	path, ok := params["path"].(string)
	if !ok || path == "" {
		return Command{}, fmt.Errorf("read_file: missing or invalid 'path' parameter")
	}
	logger.Infof("[Tool] read_file path=%s", path)

	return Command{
		Script: fmt.Sprintf("nl -ba %s", shellQuote(path)),
	}, nil
}
