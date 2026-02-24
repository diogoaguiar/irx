package ir

import (
	"bytes"
	"testing"
)

func TestPackLE_Empty(t *testing.T) {
	got := Timings{}.PackLE()
	if len(got) != 0 {
		t.Errorf("expected empty, got %d bytes", len(got))
	}
}

func TestPackLE_SingleValue(t *testing.T) {
	// 0x1234 in LE = [0x34, 0x12]
	got := Timings{0x1234}.PackLE()
	want := []byte{0x34, 0x12}
	if !bytes.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestPackLE_MultipleValues(t *testing.T) {
	// Typical IR header: 5025µs mark, 2132µs space
	timings := Timings{5025, 2132}
	got := timings.PackLE()
	// 5025 = 0x13A1 → [0xA1, 0x13]
	// 2132 = 0x0854 → [0x54, 0x08]
	want := []byte{0xA1, 0x13, 0x54, 0x08}
	if !bytes.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestUnpackLE_Empty(t *testing.T) {
	got, err := UnpackLE([]byte{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("expected empty, got %d timings", len(got))
	}
}

func TestUnpackLE_OddBytes(t *testing.T) {
	_, err := UnpackLE([]byte{0x01, 0x02, 0x03})
	if err == nil {
		t.Error("expected error for odd byte count")
	}
}

func TestPackLE_UnpackLE_Roundtrip(t *testing.T) {
	original := Timings{5025, 2132, 427, 670, 427, 1736, 427, 670, 427, 29358}
	packed := original.PackLE()
	unpacked, err := UnpackLE(packed)
	if err != nil {
		t.Fatal(err)
	}
	if len(original) != len(unpacked) {
		t.Fatalf("length mismatch: got %d, want %d", len(unpacked), len(original))
	}
	for i := range original {
		if original[i] != unpacked[i] {
			t.Errorf("index %d: got %d, want %d", i, unpacked[i], original[i])
		}
	}
}

func TestUnpackLE_PackLE_Roundtrip(t *testing.T) {
	// Start from raw bytes and roundtrip
	original := []byte{0xA1, 0x13, 0x54, 0x08, 0xAB, 0x01, 0x9E, 0x02}
	unpacked, err := UnpackLE(original)
	if err != nil {
		t.Fatal(err)
	}
	repacked := unpacked.PackLE()
	if !bytes.Equal(original, repacked) {
		t.Errorf("got %v, want %v", repacked, original)
	}
}

func TestPackLE_KnownValues(t *testing.T) {
	tests := []struct {
		name  string
		input Timings
		want  []byte
	}{
		{"zero", Timings{0}, []byte{0x00, 0x00}},
		{"max uint16", Timings{0xFFFF}, []byte{0xFF, 0xFF}},
		{"256", Timings{256}, []byte{0x00, 0x01}},
		{"one", Timings{1}, []byte{0x01, 0x00}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.input.PackLE()
			if !bytes.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestTimings_NilSafety(t *testing.T) {
	var nilTimings Timings
	got := nilTimings.PackLE()
	if len(got) != 0 {
		t.Errorf("nil timings should produce empty output, got %d bytes", len(got))
	}
}
