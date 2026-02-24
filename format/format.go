// Package format defines interfaces for IR timing serialization formats.
//
// A format converts between ir.Timings and a string representation specific
// to a particular IR blaster platform (Tuya, Broadlink, Pronto, etc.).
// All formats produce and consume strings because every IR platform
// ultimately serializes to a string (base64, hex, JSON array, etc.).
package format

import "github.com/diogoaguiar/irx/ir"

// Encoder serializes IR timings into a format-specific string representation.
type Encoder interface {
	Encode(ir.Timings) (string, error)
}

// Decoder deserializes a format-specific string into IR timings.
type Decoder interface {
	Decode(string) (ir.Timings, error)
}

// Codec combines Encoder and Decoder for formats that support both directions.
type Codec interface {
	Encoder
	Decoder
}
