package tools

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/bytedance/gopkg/util/logger"
)

// WriteFile 实现 write_file 工具。
//
// 调用约定：
//
//	{"path": "string", "content": "string"}
//
// content 必须是带行号的格式（与 read_file 通过 `nl -ba` 输出的格式对称），
// 例如：
//
//	1	package main
//	2
//	3	func main() { println("hi") }
//
// 工具会按行剥离行号前缀并要求行号严格递增；剥离后通过
// `cat > '<path>' && echo wrote N line(s) to '<path>'` 写入文件。
//
// 行号的存在让模型可以「看着行号下笔」，read_file 与 write_file 之间
// 形成对称的输入/输出契约。
type WriteFile struct{}

// Name 实现 Tool 接口。
func (WriteFile) Name() string { return "write_file" }

// numberedLine 匹配 nl -ba 输出格式：前导空白 + 行号 + 一个空白 + 内容（可空）。
// 第二个分组允许整体不存在，用于纯行号无内容的空行（nl 输出为 `     N\t`）。
var numberedLine = regexp.MustCompile(`^[ \t]*([0-9]+)(?:[ \t](.*))?$`)

// BashCommand 解析参数、剥离行号，并构造写入命令。content 通过 stdin 传递，
// 避免把任意文本嵌进 bash 脚本带来的引号转义噩梦。
func (WriteFile) BashCommand(params map[string]any) (Command, error) {
	path, ok := params["path"].(string)
	if !ok || path == "" {
		return Command{}, fmt.Errorf("write_file: missing or invalid 'path' parameter")
	}
	content, ok := params["content"].(string)
	if !ok {
		return Command{}, fmt.Errorf("write_file: missing or invalid 'content' parameter")
	}
	logger.Infof("[Tool] write_file path=%s, raw_content_size=%d", path, len(content))

	plain, n, err := stripLineNumbers(content)
	if err != nil {
		return Command{}, fmt.Errorf("write_file: %w", err)
	}

	quoted := shellQuote(path)
	return Command{
		Script: fmt.Sprintf("cat > %s && echo wrote %d line\\(s\\) to %s", quoted, n, quoted),
		Stdin:  plain,
	}, nil
}

// stripLineNumbers 从 nl 风格的 content 中剥离行号，返回纯文本及行数。
//
// 行号必须存在且严格递增；空 content 视为写入空文件。剥离后强制以 \n 结尾，
// 以贴近 POSIX 文本文件惯例（最后一行也带换行）。
func stripLineNumbers(content string) (string, int, error) {
	if content == "" {
		return "", 0, nil
	}

	body := strings.TrimRight(content, "\n")
	if body == "" {
		return "\n", 0, nil
	}

	lines := strings.Split(body, "\n")
	out := make([]string, 0, len(lines))
	prev := 0
	for i, line := range lines {
		m := numberedLine.FindStringSubmatch(line)
		if m == nil {
			return "", 0, fmt.Errorf("line %d: missing line number prefix: %q", i+1, line)
		}
		n, err := strconv.Atoi(m[1])
		if err != nil {
			return "", 0, fmt.Errorf("line %d: bad line number %q: %w", i+1, m[1], err)
		}
		if n <= prev {
			return "", 0, fmt.Errorf("line %d: line number %d not greater than previous %d", i+1, n, prev)
		}
		prev = n
		out = append(out, m[2])
	}
	return strings.Join(out, "\n") + "\n", len(out), nil
}
