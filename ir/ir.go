// Package ir defines the core IR timing representation used across all
// formats and protocols.
//
// IR signals are represented as alternating mark/space durations in
// microseconds. A mark is when the IR LED is modulated (carrier on),
// and a space is when it is off (carrier off). Index 0 is always a mark.
package ir

import (
	"encoding/binary"
	"fmt"
)

// Timings represents a sequence of alternating mark/space durations
// in microseconds. Index 0 is a mark (IR LED on), index 1 is a space
// (IR LED off), and so on.
type Timings []uint16

// PackLE encodes timings as a little-endian uint16 byte stream.
func (t Timings) PackLE() []byte {
	buf := make([]byte, len(t)*2)
	for i, v := range t {
		binary.LittleEndian.PutUint16(buf[i*2:], v)
	}
	return buf
}

// UnpackLE decodes a little-endian uint16 byte stream into Timings.
func UnpackLE(data []byte) (Timings, error) {
	if len(data)%2 != 0 {
		return nil, fmt.Errorf("ir: odd byte count: %d", len(data))
	}
	t := make(Timings, len(data)/2)
	for i := range t {
		t[i] = binary.LittleEndian.Uint16(data[i*2:])
	}
	return t, nil
}
