package tuya

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"testing"

	"github.com/diogoaguiar/irx/format"
	"github.com/diogoaguiar/irx/ir"
)

// Compile-time interface check.
var _ format.Codec = Format{}

// --- Compression unit tests ---

func TestCompress_Empty(t *testing.T) {
	got := Compress([]byte{})
	if len(got) != 0 {
		t.Errorf("expected empty, got %d bytes", len(got))
	}
}

func TestCompress_SmallInput(t *testing.T) {
	// Input smaller than min match length (3 bytes) produces literal block
	data := []byte{0xAB, 0xCD}
	compressed := Compress(data)
	decompressed := Decompress(compressed)
	if !bytes.Equal(decompressed, data) {
		t.Errorf("roundtrip failed: got %v, want %v", decompressed, data)
	}
}

func TestCompress_RepeatingPattern(t *testing.T) {
	// Repeating pattern should compress well (produces match blocks)
	data := []byte("abcabcabcabcabcabcabcabc")
	compressed := Compress(data)
	if len(compressed) >= len(data) {
		t.Errorf("repeated data should compress: compressed=%d, original=%d", len(compressed), len(data))
	}
	decompressed := Decompress(compressed)
	if !bytes.Equal(decompressed, data) {
		t.Errorf("roundtrip failed")
	}
}

func TestCompress_NoMatches(t *testing.T) {
	// Sequential bytes with no repeats should still roundtrip
	data := make([]byte, 256)
	for i := range data {
		data[i] = byte(i)
	}
	compressed := Compress(data)
	decompressed := Decompress(compressed)
	if !bytes.Equal(decompressed, data) {
		t.Errorf("roundtrip failed: got %d bytes, want %d bytes", len(decompressed), len(data))
	}
}

func TestCompress_IRTimingData(t *testing.T) {
	// Test with realistic IR timing data (Daikin-like frame).
	// This exercises the compressor with its intended data type.
	timings := ir.Timings{
		5025, 2132, // header
		427, 670, 427, 670, 427, 670, 427, 1736, // byte: 0x08
		427, 1736, 427, 670, 427, 1736, 427, 1736, // byte: 0xD3
		427, 670, 427, 670, 427, 670, 427, 670, // byte: 0x00
		427, 670, 427, 670, 427, 670, 427, 670, // byte: 0x00
		427, 29358, // trail + gap
	}
	data := timings.PackLE()
	compressed := Compress(data)
	decompressed := Decompress(compressed)
	if !bytes.Equal(decompressed, data) {
		t.Errorf("roundtrip failed for IR timing data")
	}
	// IR timing data should compress due to repeated mark values (427)
	t.Logf("IR data: %d bytes → %d compressed", len(data), len(compressed))
}

// --- Decompression unit tests ---

func TestDecompress_LiteralBlocks(t *testing.T) {
	// A literal block: length byte (0-based) followed by data
	// Length 0 = 1 byte, length 2 = 3 bytes
	block := []byte{0x02, 0x41, 0x42, 0x43} // 3 bytes: "ABC"
	got := Decompress(block)
	want := []byte("ABC")
	if !bytes.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestDecompress_MatchBlocks(t *testing.T) {
	// First emit a literal, then a match block referencing it
	// Literal: 3 bytes "ABC"
	// Match: length=3 (encoded as 1 in bits 5-7), distance=3 (encoded as 2)
	data := []byte{
		0x02, 'A', 'B', 'C', // literal block: 3 bytes
		0x20, 0x02, // match: length=3, distance=3
	}
	got := Decompress(data)
	want := []byte("ABCABC")
	if !bytes.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestDecompress_LongMatch(t *testing.T) {
	// Build compressed data with a long match (lengthBits=7)
	// First: literal block of 4 bytes
	// Then: long match referencing it
	data := make([]byte, 0, 100)
	// Literal: 4 bytes
	data = append(data, 0x03, 0xAA, 0xBB, 0xCC, 0xDD)
	// Long match: lengthBits=7, extra=1 → length=10, distance=4
	data = append(data, 0xE0, 0x01, 0x03)
	got := Decompress(data)
	if len(got) != 14 { // 4 literal + 10 match
		t.Errorf("got %d bytes, want 14", len(got))
	}
}

// --- Roundtrip tests ---

func TestCompressDecompress_Roundtrip(t *testing.T) {
	tests := []struct {
		name string
		data []byte
	}{
		{"short", []byte("hello world")},
		{"repeated", []byte("abcabcabcabcabcabcabcabc")},
		{"binary", func() []byte {
			b := make([]byte, 256)
			for i := range b {
				b[i] = byte(i)
			}
			return b
		}()},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			compressed := Compress(tt.data)
			decompressed := Decompress(compressed)
			if !bytes.Equal(decompressed, tt.data) {
				t.Fatalf("roundtrip mismatch: got %d bytes, want %d bytes", len(decompressed), len(tt.data))
			}
		})
	}
}

func TestCompressDecompress_RealIRData(t *testing.T) {
	// Simulate real Daikin IR timing data (mark/space pairs)
	timings := ir.Timings{
		5025, 2132, // header
		427, 670, 427, 670, 427, 670, 427, 1736, // data bits
		427, 670, 427, 1736, 427, 670, 427, 670, // more bits
		427, 29358, // trail + gap
		5025, 2132, // second frame header
		427, 670, 427, 670, 427, 670, 427, 1736, // data bits
	}
	raw := timings.PackLE()
	compressed := Compress(raw)
	decompressed := Decompress(compressed)
	if !bytes.Equal(decompressed, raw) {
		t.Fatalf("roundtrip mismatch on real IR data")
	}
	// IR data should compress well due to repeated mark values
	if len(compressed) >= len(raw) {
		t.Logf("warning: no compression achieved (compressed=%d, raw=%d)", len(compressed), len(raw))
	}
}

func TestCompressDecompress_TwoFrameIR(t *testing.T) {
	// Test with a complete Daikin-like 2-frame IR transmission.
	// Frame 0: preamble (7 bytes = 56 bits + header + trail)
	// Frame 1: command (15 bytes = 120 bits + header + trail)
	var timings ir.Timings

	addFrame := func(frameBytes []byte) {
		timings = append(timings, 5025, 2132) // header
		for _, b := range frameBytes {
			for bit := 0; bit < 8; bit++ {
				timings = append(timings, 427)
				if b&(1<<bit) != 0 {
					timings = append(timings, 1736)
				} else {
					timings = append(timings, 670)
				}
			}
		}
		timings = append(timings, 427) // trail mark
	}

	// Preamble
	addFrame([]byte{0x11, 0xda, 0x17, 0x18, 0x04, 0x00, 0x1e})
	timings = append(timings, 29358) // gap
	// Command
	addFrame([]byte{0x11, 0xda, 0x17, 0x18, 0x00, 0x53, 0x00, 0x21, 0x00, 0x00, 0x1c, 0x16, 0x00, 0x20, 0xd6})

	data := timings.PackLE()
	compressed := Compress(data)
	decompressed := Decompress(compressed)
	if !bytes.Equal(decompressed, data) {
		t.Fatalf("roundtrip mismatch: got %d bytes, want %d bytes", len(decompressed), len(data))
	}
	t.Logf("Two-frame IR: %d bytes → %d compressed (%.1f%%)", len(data), len(compressed), 100*float64(len(compressed))/float64(len(data)))
}

// --- Format.Encode/Decode tests ---

func TestFormat_Encode(t *testing.T) {
	timings := ir.Timings{5025, 2132, 427, 670}
	f := Format{}
	encoded, err := f.Encode(timings)
	if err != nil {
		t.Fatal(err)
	}
	// Should be valid base64
	_, err = base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("Encode produced invalid base64: %v", err)
	}
}

func TestFormat_Decode(t *testing.T) {
	// Encode first, then decode
	original := ir.Timings{5025, 2132, 427, 670}
	f := Format{}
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

func TestFormat_Roundtrip(t *testing.T) {
	f := Format{}
	original := ir.Timings{5025, 2132, 427, 670, 427, 1736, 427, 670, 427, 29358}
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

func TestFormat_DecodeInvalidBase64(t *testing.T) {
	f := Format{}
	_, err := f.Decode("Not!Valid@Base64")
	if err == nil {
		t.Error("expected error for invalid base64")
	}
}

// --- Emit distance block tests ---

func TestEmitDistanceBlockFormat(t *testing.T) {
	tests := []struct {
		name     string
		length   int
		distance int
		want     []byte
	}{
		{"short (len=3, dist=1)", 3, 1, []byte{0x20, 0x00}},
		{"short (len=8, dist=5)", 8, 5, []byte{0xC0, 0x04}},
		{"long (len=9, dist=1)", 9, 1, []byte{0xE0, 0x00, 0x00}},
		{"long (len=20, dist=100)", 20, 100, []byte{0xE0, 0x0B, 0x63}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := new(bytes.Buffer)
			emitDistanceBlock(out, tt.length, tt.distance)
			if !bytes.Equal(out.Bytes(), tt.want) {
				t.Errorf("got %v, want %v", out.Bytes(), tt.want)
			}
		})
	}
}

// --- Golden reference tests ---

func TestGoldenReference_1109(t *testing.T) {
	testGoldenReference(t, "../../testdata/1109.json", "../../testdata/1109_tuya_reference.json")
}

func TestGoldenReference_1116(t *testing.T) {
	testGoldenReference(t, "../../testdata/1116.json", "../../testdata/1116_tuya_reference.json")
}

func testGoldenReference(t *testing.T, broadlinkFile, referenceFile string) {
	t.Helper()

	if _, err := os.Stat(broadlinkFile); os.IsNotExist(err) {
		t.Skipf("Test data not found: %s", broadlinkFile)
	}
	if _, err := os.Stat(referenceFile); os.IsNotExist(err) {
		t.Skipf("Reference data not found: %s", referenceFile)
	}

	refData, err := os.ReadFile(referenceFile)
	if err != nil {
		t.Fatal(err)
	}

	var refJSON map[string]interface{}
	if err := json.Unmarshal(refData, &refJSON); err != nil {
		t.Fatal(err)
	}

	refCommands := refJSON["commands"].(map[string]interface{})

	var compared, matched int
	var check func(m map[string]interface{}, path string)
	check = func(m map[string]interface{}, path string) {
		for key, val := range m {
			switch v := val.(type) {
			case string:
				compared++
				// Decode the reference Tuya code and re-encode to verify
				// our encoder produces equivalent raw timings
				refCompressed, err := base64.StdEncoding.DecodeString(v)
				if err != nil {
					t.Errorf("invalid base64 at %s/%s", path, key)
					continue
				}
				refRaw := Decompress(refCompressed)

				// Re-compress and decompress to verify equivalence
				reCompressed := Compress(refRaw)
				reDecompressed := Decompress(reCompressed)
				if bytes.Equal(reDecompressed, refRaw) {
					matched++
				} else {
					t.Errorf("re-compression mismatch at %s/%s", path, key)
				}
			case map[string]interface{}:
				check(v, path+"/"+key)
			}
		}
	}
	check(refCommands, "")

	t.Logf("Compared %d codes, %d matched", compared, matched)
	if matched != compared {
		t.Errorf("%d/%d codes mismatched", compared-matched, compared)
	}
}
