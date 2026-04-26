// Package ui provides terminal interaction utilities for the CLI.
// It wraps github.com/chzyer/readline for robust line editing, history,
// and multi-byte character (CJK/emoji) support.
package ui

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/chzyer/readline"
)

// Terminal wraps stdin/stdout operations using chzyer/readline.
type Terminal struct {
	rl     *readline.Instance
	stdout io.Writer
}

// NewTerminal creates a Terminal backed by os.Stdin/os.Stdout with readline.
func NewTerminal() (*Terminal, error) {
	return NewTerminalWithConfig("> ")
}

// NewTerminalWithConfig creates a Terminal with a custom readline prompt.
func NewTerminalWithConfig(prompt string) (*Terminal, error) {
	rl, err := readline.NewEx(&readline.Config{
		Prompt:                 prompt,
		HistoryFile:            ".history",
		HistoryLimit:           500,
		DisableAutoSaveHistory: false,
		Stdin:                  os.Stdin,
		Stdout:                 os.Stdout,
		Stderr:                 os.Stderr,
	})
	if err != nil {
		return nil, fmt.Errorf("init readline: %w", err)
	}
	return &Terminal{rl: rl, stdout: rl.Operation.Stdout()}, nil
}

// Close releases readline resources and restores the terminal.
func (t *Terminal) Close() error {
	return t.rl.Close()
}

// Print writes text to the terminal without a trailing newline.
// Safe to call while readline is active (uses readline's internal stdout).
func (t *Terminal) Print(text string) {
	fmt.Fprint(t.stdout, text)
}

// Println writes text to the terminal followed by a newline.
// Safe to call while readline is active.
func (t *Terminal) Println(text string) {
	fmt.Fprintln(t.stdout, text)
}

// ReadInput prints the prompt and reads a single line of user input.
// The returned string is trimmed of leading/trailing whitespace.
// Returns an error if reading fails (e.g., EOF or interrupt).
func (t *Terminal) ReadInput(prompt string) (string, error) {
	t.rl.SetPrompt(prompt)
	line, err := t.rl.Readline()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

// Confirm displays an operation description and asks the user for y/n confirmation.
// Returns true if the user confirms (inputs "y" or "Y"), false otherwise.
func (t *Terminal) Confirm(operation string) bool {
	// Print operation details using readline's safe stdout
	fmt.Fprintf(t.stdout, "\n%s\nApprove? [y/N]: ", operation)

	// Temporarily suppress readline prompt for the confirmation read
	oldPrompt := t.rl.Config.Prompt
	t.rl.SetPrompt("")
	resp, err := t.rl.Readline()
	t.rl.SetPrompt(oldPrompt)
	if err != nil {
		return false
	}
	resp = strings.TrimSpace(strings.ToLower(resp))
	return resp == "y" || resp == "yes"
}
