package raw

import (
	"testing"

	"github.com/diogoaguiar/irx/format"
	"github.com/diogoaguiar/irx/ir"
)

// Compile-time interface check.
var _ format.Codec = Format{}

func TestFormat_Encode(t *testing.T) {
	f := Format{}
	timings := ir.Timings{5025, 2132, 427, 670}
	got, err := f.Encode(timings)
	if err != nil {
		t.Fatal(err)
	}
	want := "[5025,2132,427,670]"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestFormat_Decode(t *testing.T) {
	f := Format{}
	got, err := f.Decode("[5025,2132,427,670]")
	if err != nil {
		t.Fatal(err)
	}
	want := ir.Timings{5025, 2132, 427, 670}
	if len(got) != len(want) {
		t.Fatalf("length mismatch: got %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("index %d: got %d, want %d", i, got[i], want[i])
		}
	}
}

func TestFormat_Roundtrip(t *testing.T) {
	f := Format{}
	original := ir.Timings{5025, 2132, 427, 670, 427, 1736, 427, 29358}
	encoded, err := f.Encode(original)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := f.Decode(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if len(decoded) != len(original) {
		t.Fatalf("length mismatch: got %d, want %d", len(decoded), len(original))
	}
	for i := range original {
		if original[i] != decoded[i] {
			t.Errorf("index %d: got %d, want %d", i, decoded[i], original[i])
		}
	}
}

func TestFormat_Decode_InvalidJSON(t *testing.T) {
	f := Format{}
	_, err := f.Decode("not json")
	if err == nil {
		t.Error("expected error for invalid JSON")
	}
}

func TestFormat_Decode_NegativeValues(t *testing.T) {
	f := Format{}
	// Negative values can't fit in uint16
	_, err := f.Decode("[-1, 5025]")
	if err == nil {
		t.Error("expected error for negative values")
	}
}

func TestFormat_Encode_Empty(t *testing.T) {
	f := Format{}
	got, err := f.Encode(ir.Timings{})
	if err != nil {
		t.Fatal(err)
	}
	if got != "[]" {
		t.Errorf("got %q, want %q", got, "[]")
	}
}

func TestFormat_Decode_EmptyArray(t *testing.T) {
	f := Format{}
	got, err := f.Decode("[]")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("expected empty timings, got %d", len(got))
	}
}
