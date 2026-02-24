// Package raw implements a simple JSON array format for IR timings.
//
// This format represents IR timings as a JSON array of uint16 values,
// e.g., [5025,2132,427,670,427,1736]. It is useful for debugging,
// interchange between tools, and as a human-readable representation.
package raw

import (
	"encoding/json"
	"fmt"

	"github.com/diogoaguiar/irx/ir"
)

// Format implements format.Codec for JSON array representation.
type Format struct{}

// Encode serializes IR timings as a JSON array of uint16 values.
func (Format) Encode(t ir.Timings) (string, error) {
	data, err := json.Marshal([]uint16(t))
	if err != nil {
		return "", fmt.Errorf("raw: %w", err)
	}
	return string(data), nil
}

// Decode parses a JSON array of uint16 values into IR timings.
func (Format) Decode(s string) (ir.Timings, error) {
	var t []uint16
	if err := json.Unmarshal([]byte(s), &t); err != nil {
		return nil, fmt.Errorf("raw: invalid JSON: %w", err)
	}
	return ir.Timings(t), nil
}
