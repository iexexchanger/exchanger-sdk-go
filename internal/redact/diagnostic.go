// Package redact writes fixed diagnostics for SDK values containing request data.
package redact

import (
	"fmt"
	"io"
	"strconv"
)

// Format writes a fixed diagnostic without reflecting over the original value.
// Quoted formatting keeps the ordinary string representation of that label.
func Format(state fmt.State, verb rune, label string) {
	if verb == 'q' {
		label = strconv.Quote(label)
	}
	_, _ = io.WriteString(state, label)
}
