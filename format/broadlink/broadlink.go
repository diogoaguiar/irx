// Package broadlink implements the Broadlink IR blaster format.
//
// Broadlink devices encode IR timings using a proprietary binary format
// where durations are stored in units of approximately 32.84 microseconds
// (269/8192 seconds). Short durations (< 256 units) use a single byte,
// while longer durations use a 3-byte extended encoding (0x00 prefix
// followed by big-endian uint16).
//
// The binary payload is then base64-encoded for transmission.
//
// References:
//   - https://github.com/mjg59/python-broadlink/issues/57
//   - https://community.home-assistant.io/t/broadlink-ir-rawdata-format/88192
package broadlink

import (
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/diogoaguiar/irx/ir"
)

const (
	// Unit is the time unit used by Broadlink devices (~32.84 microseconds).
	Unit = 269.0 / 8192.0
)

// ErrNotSupported indicates that encoding to Broadlink format is not yet implemented.
var ErrNotSupported = errors.New("broadlink: encoding not supported")

// Format implements format.Decoder for Broadlink IR blasters.
type Format struct{}

// Encode is not currently supported for Broadlink format.
func (Format) Encode(ir.Timings) (string, error) {
	return "", ErrNotSupported
}

// Decode converts a Broadlink base64 IR code to IR timings.
func (Format) Decode(s string) (ir.Timings, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, fmt.Errorf("broadlink: empty code")
	}

	decoded, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("broadlink: invalid base64: %w", err)
	}

	hexString := fmt.Sprintf("%x", decoded)

	durations, err := parseDurations(hexString)
	if err != nil {
		return nil, fmt.Errorf("broadlink: %w", err)
	}

	if len(durations) == 0 {
		return nil, fmt.Errorf("broadlink: no IR durations found")
	}

	result := make(ir.Timings, 0, len(durations))
	for _, duration := range durations {
		microseconds := int(math.Ceil(float64(duration) / Unit))
		if microseconds < 65535 {
			result = append(result, uint16(microseconds))
		}
	}

	if len(result) == 0 {
		return nil, fmt.Errorf("broadlink: all durations filtered out (too large for uint16)")
	}

	return result, nil
}

func parseDurations(hexString string) ([]int, error) {
	if len(hexString) < 8 {
		return nil, fmt.Errorf("invalid format: too short (min 8 hex chars)")
	}

	lengthHex := hexString[6:8] + hexString[4:6]
	length64, err := parseHexToInt(lengthHex)
	if err != nil {
		return nil, fmt.Errorf("invalid payload length: %w", err)
	}
	length := int(length64)

	var durations []int
	i := 8

	for i < length*2+8 {
		if i+2 > len(hexString) {
			break
		}

		hexValue := hexString[i : i+2]

		if hexValue == "00" {
			if i+6 > len(hexString) {
				return nil, fmt.Errorf("truncated extended duration at position %d", i)
			}
			hexValue = hexString[i+2:i+4] + hexString[i+4:i+6]
			i += 4
		}

		val, err := parseHexToInt(hexValue)
		if err != nil {
			return nil, fmt.Errorf("invalid hex value '%s' at position %d: %w", hexValue, i, err)
		}

		durations = append(durations, int(val))
		i += 2
	}

	return durations, nil
}

func parseHexToInt(hexStr string) (int64, error) {
	var val int64
	_, err := fmt.Sscanf(hexStr, "%x", &val)
	return val, err
}
