// Package echo is the shared logic behind both the CLI (`asc echo`) and the
// MCP tool (`echo`). Keep it free of I/O so both front ends can call it.
package echo

import "strings"

// Echo returns text unchanged, or upper-cased when upper is true.
func Echo(text string, upper bool) string {
	if upper {
		return strings.ToUpper(text)
	}
	return text
}
