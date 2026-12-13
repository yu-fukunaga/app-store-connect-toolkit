// Package onepassword reads items and secrets with the 1Password CLI (op).
// It knows nothing about what the items are for.
package onepassword

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// Item is the part of `op item get --format json` that callers need.
// Field values are included, so do not read items whose fields are secret
// unless that is intended; prefer Read for secrets.
type Item struct {
	ID      string
	VaultID string
	Fields  []Field
	Files   []File
}

// Field is one field of an item.
type Field struct {
	Label string
	Value string
}

// File is one attachment of an item.
type File struct {
	Name string
}

// Field returns the value of the first field whose label matches, ignoring
// case and surrounding spaces.
func (it Item) Field(label string) (string, bool) {
	want := strings.ToLower(strings.TrimSpace(label))
	for _, f := range it.Fields {
		if strings.ToLower(strings.TrimSpace(f.Label)) == want {
			return f.Value, true
		}
	}
	return "", false
}

// Reference builds a secret reference, op://vault/item/field. IDs work as
// well as names; IDs keep working when things are renamed.
func Reference(vault, item, field string) string {
	return "op://" + vault + "/" + item + "/" + field
}

// runFunc runs op with args and returns its stdout.
type runFunc func(ctx context.Context, args ...string) ([]byte, error)

// DefaultTimeout bounds one op call. It leaves time to answer a Touch ID
// prompt, but a prompt nobody answers fails instead of hanging the caller.
const DefaultTimeout = 60 * time.Second

// CLI calls the op command.
type CLI struct {
	run     runFunc
	timeout time.Duration
}

// New returns a CLI that runs op from PATH, each call bounded by DefaultTimeout.
func New() *CLI {
	return &CLI{run: runOp, timeout: DefaultTimeout}
}

// GetItem reads an item by ID or name, from whichever vault holds it.
func (c *CLI) GetItem(ctx context.Context, item string) (Item, error) {
	out, err := c.call(ctx, "item", "get", item, "--format", "json")
	if err != nil {
		return Item{}, err
	}
	return parseItem(out)
}

// Read returns the secret a reference points to. The caller clears it after use.
func (c *CLI) Read(ctx context.Context, reference string) ([]byte, error) {
	return c.call(ctx, "read", "--no-newline", reference)
}

// call runs op with the timeout applied, and says so when it ran out.
func (c *CLI) call(ctx context.Context, args ...string) ([]byte, error) {
	timeout := c.timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := c.run(ctx, args...)
	if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return nil, fmt.Errorf("op %s: no answer from 1Password within %s (was a Touch ID prompt left open?)", args[0], timeout)
	}
	return out, err
}

func parseItem(data []byte) (Item, error) {
	var raw struct {
		ID    string `json:"id"`
		Vault struct {
			ID string `json:"id"`
		} `json:"vault"`
		Fields []struct {
			Label string `json:"label"`
			Value string `json:"value"`
		} `json:"fields"`
		Files []struct {
			Name string `json:"name"`
		} `json:"files"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return Item{}, fmt.Errorf("parse op output: %w", err)
	}
	it := Item{ID: raw.ID, VaultID: raw.Vault.ID}
	for _, f := range raw.Fields {
		it.Fields = append(it.Fields, Field{Label: f.Label, Value: f.Value})
	}
	for _, f := range raw.Files {
		it.Files = append(it.Files, File{Name: f.Name})
	}
	return it, nil
}

func runOp(ctx context.Context, args ...string) ([]byte, error) {
	var stdout, stderr bytes.Buffer
	// Fixed command; the arguments come from the caller's configuration.
	cmd := exec.CommandContext(ctx, "op", args...) //nolint:gosec // G204: see above
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, errors.New("op: the 1Password CLI is not on PATH")
		}
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, fmt.Errorf("op %s: %s", args[0], msg)
		}
		return nil, fmt.Errorf("op %s: %w", args[0], err)
	}
	return stdout.Bytes(), nil
}
