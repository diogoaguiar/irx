// Package protocol defines interfaces for IR protocol encoders.
//
// A protocol converts device-specific commands (mode, fan speed,
// temperature, address, etc.) into IR timing sequences. The params
// map uses string keys and values for uniform CLI integration;
// each protocol validates its own parameters.
package protocol

import "github.com/diogoaguiar/irx/ir"

// Encoder generates IR timings for a device command.
// The params map varies per protocol (e.g., mode/fan/temp for AC
// protocols, address/command for NEC, etc.).
type Encoder interface {
	Encode(params map[string]string) (ir.Timings, error)
}
