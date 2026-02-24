package daikin

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/diogoaguiar/irx/format/tuya"
	"github.com/diogoaguiar/irx/ir"
	"github.com/diogoaguiar/irx/protocol"
)

// Compile-time interface check.
var _ protocol.Encoder = Protocol{}

// decodeRefBytes extracts Daikin protocol bytes from a Tuya-encoded IR code.
func decodeRefBytes(tuyaCode string) [][]byte {
	tuyaFmt := tuya.Format{}
	timings, err := tuyaFmt.Decode(tuyaCode)
	if err != nil {
		return nil
	}

	var frames [][]byte
	var bits []int
	i := 0

	flushBits := func() {
		if len(bits) == 0 {
			return
		}
		var fb []byte
		for bi := 0; bi+7 < len(bits); bi += 8 {
			var v byte
			for j := 0; j < 8; j++ {
				v |= byte(bits[bi+j]) << j
			}
			fb = append(fb, v)
		}
		frames = append(frames, fb)
		bits = nil
	}

	for i < len(timings) {
		if timings[i] > 3000 {
			flushBits()
			i += 2
			continue
		}
		if i+1 < len(timings) {
			mark, space := timings[i], timings[i+1]
			if mark > 200 && mark < 600 {
				if space > 20000 {
					flushBits()
					i += 2
					continue
				}
				if space < 1100 {
					bits = append(bits, 0)
				} else {
					bits = append(bits, 1)
				}
				i += 2
			} else {
				i++
			}
		} else {
			i++
		}
	}
	flushBits()
	return frames
}

// TestEncodeFrame_AllCodes validates the Daikin frame encoder against all
// known-working codes from the SmartIR 1109 device file (Daikin BRC4C158).
func TestEncodeFrame_AllCodes(t *testing.T) {
	refFile := "../../testdata/1109_tuya_reference.json"
	if _, err := os.Stat(refFile); os.IsNotExist(err) {
		t.Skip("Reference data not found")
	}

	data, err := os.ReadFile(refFile)
	if err != nil {
		t.Fatal(err)
	}

	var refJSON map[string]interface{}
	if err := json.Unmarshal(data, &refJSON); err != nil {
		t.Fatal(err)
	}

	cmds := refJSON["commands"].(map[string]interface{})
	total, matched := 0, 0

	// Test off
	refFrames := decodeRefBytes(cmds["off"].(string))
	genFrame, err := EncodeFrame(ModeOff, "", 0)
	if err != nil {
		t.Fatalf("Failed to encode off: %v", err)
	}
	total++
	if bytesEqual(refFrames[1], genFrame) {
		matched++
	} else {
		t.Logf("MISMATCH off: ref=%x gen=%x", refFrames[1], genFrame)
	}

	// Test all mode/fan/temp combinations
	for _, mode := range []string{ModeCool, ModeHeat, ModeFan, ModeDry} {
		modeMap, ok := cmds[mode].(map[string]interface{})
		if !ok {
			continue
		}
		for _, fan := range []string{FanLow, FanMedium, FanHigh} {
			fanMap, ok := modeMap[fan].(map[string]interface{})
			if !ok {
				continue
			}
			for tempStr, codeVal := range fanMap {
				code, ok := codeVal.(string)
				if !ok {
					continue
				}

				temp := 0
				for _, c := range tempStr {
					temp = temp*10 + int(c-'0')
				}

				total++
				refFrames := decodeRefBytes(code)
				genFrame, err := EncodeFrame(mode, fan, temp)
				if err != nil {
					t.Errorf("Failed to encode %s/%s/%d: %v", mode, fan, temp, err)
					continue
				}

				if bytesEqual(refFrames[1], genFrame) {
					matched++
				} else {
					t.Logf("MISMATCH %s/%s/%d: ref=%x gen=%x", mode, fan, temp, refFrames[1], genFrame)
				}
			}
		}
	}

	t.Logf("Protocol bytes: %d/%d matched", matched, total)

	// Allow the 2 known mismatches (heat/low/16 aux flag, heat/medium/21 source data error)
	if total-matched > 2 {
		t.Errorf("Too many mismatches: %d (expected at most 2)", total-matched)
	}
}

// TestGenerate_OutputFormat verifies that Generate produces valid IR timings.
func TestGenerate_OutputFormat(t *testing.T) {
	timings, err := Generate(ModeCool, FanLow, 23)
	if err != nil {
		t.Fatal(err)
	}

	if len(timings) == 0 {
		t.Fatal("Generated empty timings")
	}

	// Should be odd number of timings (ends with a trail mark)
	if len(timings)%2 != 1 {
		t.Errorf("Expected odd number of timings (ends with trail mark), got %d", len(timings))
	}

	// Verify it can be encoded as Tuya format
	tuyaFmt := tuya.Format{}
	encoded, err := tuyaFmt.Encode(timings)
	if err != nil {
		t.Fatalf("Failed to encode as Tuya: %v", err)
	}
	if encoded == "" {
		t.Fatal("Empty Tuya encoding")
	}

	t.Logf("Generated cool/low/23: %d timings", len(timings))
}

// TestGenerate_Errors tests invalid parameter handling.
func TestGenerate_Errors(t *testing.T) {
	tests := []struct {
		name string
		mode string
		fan  string
		temp int
	}{
		{"invalid mode", "turbo", "low", 23},
		{"invalid fan", "cool", "turbo", 23},
		{"temp too low", "cool", "low", 10},
		{"temp too high", "cool", "low", 40},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Generate(tt.mode, tt.fan, tt.temp)
			if err == nil {
				t.Error("Expected error, got nil")
			}
		})
	}
}

// --- Frame encoding unit tests ---

func TestEncodeFrame_Off(t *testing.T) {
	frame, err := EncodeFrame(ModeOff, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(frame) != 15 {
		t.Fatalf("expected 15 bytes, got %d", len(frame))
	}
	// Verify header
	if frame[0] != 0x11 || frame[1] != 0xda || frame[2] != 0x17 || frame[3] != 0x18 {
		t.Errorf("wrong header: %x", frame[:4])
	}
	// Mode code should be 0x00 (off)
	if frame[7] != 0x00 {
		t.Errorf("off mode code: got 0x%02x, want 0x00", frame[7])
	}
}

func TestEncodeFrame_ModeSpecificOff(t *testing.T) {
	tests := []struct {
		mode     string
		wantByte5High byte // expected byte5 value (should have bit 5 set)
		wantByte7     byte // mode code with power bit cleared
	}{
		{ModeOffCool, 0x73, 0x20}, // cool off: byte5=0x53|0x20=0x73, byte7=0x21&^0x01=0x20
		{ModeOffHeat, 0x73, 0x10}, // heat off
		{ModeOffFan, 0x63, 0x00},  // fan off
	}

	for _, tt := range tests {
		t.Run(tt.mode, func(t *testing.T) {
			frame, err := EncodeFrame(tt.mode, "", 0)
			if err != nil {
				t.Fatal(err)
			}
			if frame[5] != tt.wantByte5High {
				t.Errorf("byte5: got 0x%02x, want 0x%02x", frame[5], tt.wantByte5High)
			}
			if frame[7] != tt.wantByte7 {
				t.Errorf("byte7: got 0x%02x, want 0x%02x", frame[7], tt.wantByte7)
			}
			// Power bit (bit 0) should be cleared
			if frame[7]&0x01 != 0 {
				t.Error("power bit should be cleared for mode-specific off")
			}
		})
	}
}

func TestEncodeFrame_InvalidMode(t *testing.T) {
	_, err := EncodeFrame("turbo", "low", 23)
	if err == nil {
		t.Error("expected error for invalid mode")
	}
}

func TestEncodeFrame_InvalidFan(t *testing.T) {
	_, err := EncodeFrame("cool", "turbo", 23)
	if err == nil {
		t.Error("expected error for invalid fan")
	}
}

func TestEncodeFrame_TempOutOfRange(t *testing.T) {
	_, err := EncodeFrame("cool", "low", 10)
	if err == nil {
		t.Error("expected error for temp too low")
	}
	_, err = EncodeFrame("cool", "low", 40)
	if err == nil {
		t.Error("expected error for temp too high")
	}
}

func TestEncodeFrame_Checksum(t *testing.T) {
	frame, err := EncodeFrame(ModeCool, FanLow, 23)
	if err != nil {
		t.Fatal(err)
	}
	// Verify checksum = sum(bytes 0-13) & 0xFF
	var sum byte
	for _, b := range frame[:14] {
		sum += b
	}
	if frame[14] != sum {
		t.Errorf("checksum: got 0x%02x, want 0x%02x", frame[14], sum)
	}
}

// --- FrameToTimings unit tests ---

func TestFrameToTimings_HeaderTiming(t *testing.T) {
	frame := []byte{0x00}
	timings := FrameToTimings(frame)
	if timings[0] != HeaderMark {
		t.Errorf("first mark: got %d, want %d", timings[0], HeaderMark)
	}
	if timings[1] != HeaderSpace {
		t.Errorf("first space: got %d, want %d", timings[1], HeaderSpace)
	}
}

func TestFrameToTimings_BitEncoding(t *testing.T) {
	// Byte 0x01 = bit 0 is 1, bits 1-7 are 0 (LSB first)
	frame := []byte{0x01}
	timings := FrameToTimings(frame)
	// After header (2 timings), first bit pair should be mark + OneSpace
	if timings[2] != BitMark {
		t.Errorf("bit mark: got %d, want %d", timings[2], BitMark)
	}
	if timings[3] != OneSpace {
		t.Errorf("bit 0 (=1) space: got %d, want %d", timings[3], OneSpace)
	}
	// Second bit should be mark + ZeroSpace
	if timings[5] != ZeroSpace {
		t.Errorf("bit 1 (=0) space: got %d, want %d", timings[5], ZeroSpace)
	}
}

func TestFrameToTimings_LSBFirst(t *testing.T) {
	// Byte 0x80 = bit 7 is 1, bits 0-6 are 0
	frame := []byte{0x80}
	timings := FrameToTimings(frame)
	// First 7 bits should be zero spaces
	for bit := 0; bit < 7; bit++ {
		spaceIdx := 2 + bit*2 + 1 // header(2) + bit*2(mark+space) + 1(space)
		if timings[spaceIdx] != ZeroSpace {
			t.Errorf("bit %d space: got %d, want %d (ZeroSpace)", bit, timings[spaceIdx], ZeroSpace)
		}
	}
	// Bit 7 should be one space
	spaceIdx := 2 + 7*2 + 1
	if timings[spaceIdx] != OneSpace {
		t.Errorf("bit 7 space: got %d, want %d (OneSpace)", timings[spaceIdx], OneSpace)
	}
}

func TestFrameToTimings_FrameGap(t *testing.T) {
	frame1 := []byte{0x00}
	frame2 := []byte{0x00}
	timings := FrameToTimings(frame1, frame2)
	// Find the gap between frames
	// Frame 1: header(2) + 8 bits(16) + trail(1) + gap(1) = 20
	gapIdx := 2 + 16 + 1 // header + bits + trail mark, then gap
	if timings[gapIdx] != FrameGap {
		t.Errorf("frame gap: got %d, want %d", timings[gapIdx], FrameGap)
	}
}

func TestFrameToTimings_TotalLength(t *testing.T) {
	// Single 1-byte frame: header(2) + 8bits(16) + trail(1) = 19
	timings := FrameToTimings([]byte{0x00})
	if len(timings) != 19 {
		t.Errorf("1-byte frame length: got %d, want 19", len(timings))
	}

	// Two frames: 19 + gap(1) + 19 = 39
	timings = FrameToTimings([]byte{0x00}, []byte{0x00})
	if len(timings) != 39 {
		t.Errorf("two 1-byte frames length: got %d, want 39", len(timings))
	}

	// Daikin: preamble(7 bytes) + command(15 bytes)
	// Frame 0: 2 + 7*16 + 1 = 115
	// Gap: 1
	// Frame 1: 2 + 15*16 + 1 = 243
	// Total: 115 + 1 + 243 = 359
	preamble := make([]byte, 7)
	command := make([]byte, 15)
	timings = FrameToTimings(preamble, command)
	if len(timings) != 359 {
		t.Errorf("Daikin frame length: got %d, want 359", len(timings))
	}
}

// --- Protocol interface tests ---

func TestProtocol_Encode(t *testing.T) {
	p := Protocol{}
	timings, err := p.Encode(map[string]string{
		"mode": "cool",
		"fan":  "low",
		"temp": "23",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(timings) == 0 {
		t.Fatal("expected non-empty timings")
	}
}

func TestProtocol_Encode_Defaults(t *testing.T) {
	p := Protocol{}
	// Only mode provided, fan and temp should default
	timings, err := p.Encode(map[string]string{"mode": "cool"})
	if err != nil {
		t.Fatal(err)
	}
	if len(timings) == 0 {
		t.Fatal("expected non-empty timings")
	}
}

func TestProtocol_Encode_MissingMode(t *testing.T) {
	p := Protocol{}
	_, err := p.Encode(map[string]string{"fan": "low"})
	if err == nil {
		t.Error("expected error for missing mode")
	}
}

func TestProtocol_Encode_InvalidTemp(t *testing.T) {
	p := Protocol{}
	_, err := p.Encode(map[string]string{"mode": "cool", "temp": "abc"})
	if err == nil {
		t.Error("expected error for invalid temp")
	}
}

// --- Preamble tests ---

func TestPreamble_Structure(t *testing.T) {
	timings, err := Generate(ModeCool, FanLow, 23)
	if err != nil {
		t.Fatal(err)
	}
	// Decode preamble from timings
	frames := decodeRefTimings(timings)
	if len(frames) < 2 {
		t.Fatalf("expected at least 2 frames, got %d", len(frames))
	}
	preamble := frames[0]
	if len(preamble) != 7 {
		t.Fatalf("preamble length: got %d, want 7", len(preamble))
	}
	// Verify header bytes
	if preamble[0] != 0x11 || preamble[1] != 0xda || preamble[2] != 0x17 || preamble[3] != 0x18 {
		t.Errorf("wrong preamble header: %x", preamble[:4])
	}
	// Verify checksum
	var sum byte
	for _, b := range preamble[:6] {
		sum += b
	}
	if preamble[6] != sum {
		t.Errorf("preamble checksum: got 0x%02x, want 0x%02x", preamble[6], sum)
	}
}

func TestPreamble_ModeFlags(t *testing.T) {
	// Auto mode should set extended flag in preamble
	timings, err := Generate(ModeAuto, FanLow, 23)
	if err != nil {
		t.Fatal(err)
	}
	frames := decodeRefTimings(timings)
	if len(frames) < 1 {
		t.Fatal("no frames decoded")
	}
	preamble := frames[0]
	// Auto mode: byte4 should have 0x10 flag → preamble[4] = 0x04 | 0x10 = 0x14
	if preamble[4] != 0x14 {
		t.Errorf("auto preamble byte4: got 0x%02x, want 0x14", preamble[4])
	}
}

// decodeRefTimings extracts protocol frames from raw IR timings.
func decodeRefTimings(timings ir.Timings) [][]byte {
	var frames [][]byte
	var bits []int
	i := 0

	flushBits := func() {
		if len(bits) == 0 {
			return
		}
		var fb []byte
		for bi := 0; bi+7 < len(bits); bi += 8 {
			var v byte
			for j := 0; j < 8; j++ {
				v |= byte(bits[bi+j]) << j
			}
			fb = append(fb, v)
		}
		frames = append(frames, fb)
		bits = nil
	}

	for i < len(timings) {
		if timings[i] > 3000 {
			flushBits()
			i += 2
			continue
		}
		if i+1 < len(timings) {
			mark, space := timings[i], timings[i+1]
			if mark > 200 && mark < 600 {
				if space > 20000 {
					flushBits()
					i += 2
					continue
				}
				if space < 1100 {
					bits = append(bits, 0)
				} else {
					bits = append(bits, 1)
				}
				i += 2
			} else {
				i++
			}
		} else {
			i++
		}
	}
	flushBits()
	return frames
}

func bytesEqual(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
