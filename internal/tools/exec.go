package tools

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/bytedance/gopkg/util/logger"
)

// Command describes a bash invocation.
//
// Script is fed to `bash -c`. Stdin (when non-empty) is piped to the
// command's standard input — used by write_file to deliver file content
// without embedding it in the script body.
type Command struct {
	Script string
	Stdin  string
}

// RunBash executes cmd and returns combined stdout+stderr along with any
// exec error. stderr is appended after stdout (separated by a newline if
// stdout did not already end with one) so callers see both streams.
func RunBash(cmd Command) (string, error) {
	proc := exec.Command("bash", "-c", cmd.Script)
	if cmd.Stdin != "" {
		proc.Stdin = strings.NewReader(cmd.Stdin)
	}
	var stdout, stderr bytes.Buffer
	proc.Stdout = &stdout
	proc.Stderr = &stderr

	logger.Debugf("[BashExec] script=%q, stdin_size=%d", cmd.Script, len(cmd.Stdin))
	start := time.Now()
	err := proc.Run()
	elapsed := time.Since(start)

	output := stdout.String()
	if errOut := stderr.String(); errOut != "" {
		if output != "" && !strings.HasSuffix(output, "\n") {
			output += "\n"
		}
		output += errOut
	}

	if err != nil {
		logger.Warnf("[BashExec] failed: elapsed=%v, err=%v", elapsed, err)
		return output, fmt.Errorf("bash exec: %w", err)
	}
	logger.Debugf("[BashExec] ok: elapsed=%v, output_size=%d", elapsed, len(output))
	return output, nil
}

// shellQuote 把 s 包成 bash 单引号字符串，安全转义内部的单引号。
// 用于把任意路径或字符串拼进 bash 命令而不被 shell 解释。
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
