package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestParseToolCalls 验证 XML 解析能正确抽取 name + params。
func TestParseToolCalls(t *testing.T) {
	xml := `chitchat <tool_call>
<name>read_file</name>
<params>
{"path": "/tmp/foo"}
</params>
</tool_call> trailing`
	calls, err := ParseToolCalls(xml)
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 {
		t.Fatalf("want 1 call, got %d", len(calls))
	}
	if calls[0].Name != "read_file" {
		t.Fatalf("name=%q", calls[0].Name)
	}
	if got := calls[0].Params["path"]; got != "/tmp/foo" {
		t.Fatalf("path=%v", got)
	}
}

// TestParseToolCalls_Multiple 验证可同时解析多个 tool_call。
func TestParseToolCalls_Multiple(t *testing.T) {
	xml := `<tool_call><name>a</name><params>{}</params></tool_call>
<tool_call><name>b</name><params>{"x":1}</params></tool_call>`
	calls, err := ParseToolCalls(xml)
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 {
		t.Fatalf("want 2, got %d", len(calls))
	}
	if calls[0].Name != "a" || calls[1].Name != "b" {
		t.Fatalf("names=%v", []string{calls[0].Name, calls[1].Name})
	}
}

// TestReadFile_Roundtrip 用真实文件验证 read_file 通过 nl 输出带行号内容。
func TestReadFile_Roundtrip(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.txt")
	if err := os.WriteFile(src, []byte("hello\n\nworld\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	res := NewRegistry().Run(ToolCall{
		Name:   "read_file",
		Params: map[string]any{"path": src},
	})
	if !res.Success {
		t.Fatalf("read failed: %s", res.Error)
	}
	// nl -ba 应该给三行都编号
	if !strings.Contains(res.Output, "1\thello") {
		t.Fatalf("missing '1\\thello' in:\n%s", res.Output)
	}
	if !strings.Contains(res.Output, "3\tworld") {
		t.Fatalf("missing '3\\tworld' in:\n%s", res.Output)
	}
}

// TestWriteFile_FromNlOutput 验证 read_file 的输出可直接喂给 write_file，
// 文件内容能精确还原（行号被剥离）。这是 read/write 对称契约的核心保证。
func TestWriteFile_FromNlOutput(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.txt")
	dst := filepath.Join(dir, "dst.txt")

	original := "hello\n\nworld\n"
	if err := os.WriteFile(src, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}

	reg := NewRegistry()

	readRes := reg.Run(ToolCall{
		Name:   "read_file",
		Params: map[string]any{"path": src},
	})
	if !readRes.Success {
		t.Fatalf("read failed: %s", readRes.Error)
	}

	writeRes := reg.Run(ToolCall{
		Name: "write_file",
		Params: map[string]any{
			"path":    dst,
			"content": readRes.Output,
		},
	})
	if !writeRes.Success {
		t.Fatalf("write failed: %s", writeRes.Error)
	}

	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != original {
		t.Fatalf("roundtrip mismatch:\nwant %q\n got %q", original, string(got))
	}
}

// TestStripLineNumbers_Errors 验证非法格式被正确拒绝。
func TestStripLineNumbers_Errors(t *testing.T) {
	cases := []struct {
		name    string
		content string
		wantErr string
	}{
		{"missing prefix", "no number here\n", "missing line number prefix"},
		{"non-monotonic", "  1\tfoo\n  1\tbar\n", "not greater than previous"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, _, err := stripLineNumbers(c.content)
			if err == nil {
				t.Fatalf("want error containing %q, got nil", c.wantErr)
			}
			if !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("err=%v, want substring %q", err, c.wantErr)
			}
		})
	}
}
