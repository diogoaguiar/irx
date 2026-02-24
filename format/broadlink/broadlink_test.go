package broadlink

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/diogoaguiar/irx/format"
	tuyafmt "github.com/diogoaguiar/irx/format/tuya"
	"github.com/diogoaguiar/irx/ir"
)

// Compile-time interface check.
var _ format.Decoder = Format{}

func TestFormat_Decode_ValidCode(t *testing.T) {
	// A known Broadlink code (Daikin off command from testdata/1109.json)
	code := "JgBsAaVGDDoMFw4WDBcPOAwXDhYOFQ4WDTkNFww7DDoNFw06DDoNOg06DToMFw45DRcNFg4VDhYOFQ0XDTkNOg0XDRYOFQ4WDhUOOQ0WDRcOFQ4WDxQPFQwXDhUOFg4VDhYNFg4VDRcMOw05DToNOg0WDxUPFA4AA8SmRQ06DBcPFQ0WDjkMFw4WDBcOFgw6DRcNOgw6DRcOOQw6DToNOg06DRYPOA0WDRcNFg4WDBcNFw44DToNFg0WDhUNFw8UDxUNFg0WDxUOFQ4WDDoNOg0XDhUOFg0WDToNFg4WDRYPFA4WDRYNFw4VDxQOFg4VDhYMFw4VDhYOFQ4WDBgNFg4VDhUOFgwXDhYMFw4VDxUOFQ4WDRYNFg4WDhUNFw0WDhUPFQw7DBcNFwwXDhUOOQ45DRYPOA0XDRYOFQ4WDhUOFg0WDhYNFg4VDxUNFg4VDhYOFQ4WDToMFw4VDjkNOg0WDRcOFQ45DRYOOQ0ADQUAAAAAAAAAAAAA"
	f := Format{}
	timings, err := f.Decode(code)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if len(timings) == 0 {
		t.Fatal("expected non-empty timings")
	}
	// First timing should be a header mark (~5000+µs range)
	if timings[0] < 3000 {
		t.Errorf("first timing %d seems too small for a header mark", timings[0])
	}
}

func TestFormat_Decode_ShortInput(t *testing.T) {
	f := Format{}
	_, err := f.Decode("JgA=")
	if err == nil {
		t.Error("expected error for short input")
	}
}

func TestFormat_Decode_InvalidBase64(t *testing.T) {
	f := Format{}
	_, err := f.Decode("Not!Valid@Base64")
	if err == nil {
		t.Error("expected error for invalid base64")
	}
}

func TestFormat_Decode_EmptyString(t *testing.T) {
	f := Format{}
	_, err := f.Decode("")
	if err == nil {
		t.Error("expected error for empty string")
	}
}

func TestFormat_Decode_Whitespace(t *testing.T) {
	f := Format{}
	_, err := f.Decode("   ")
	if err == nil {
		t.Error("expected error for whitespace-only string")
	}
}

func TestFormat_Encode_ReturnsError(t *testing.T) {
	f := Format{}
	_, err := f.Encode(ir.Timings{5025, 2132})
	if err == nil {
		t.Error("expected ErrNotSupported")
	}
	if err != ErrNotSupported {
		t.Errorf("expected ErrNotSupported, got: %v", err)
	}
}

// TestBroadlinkToTuya_CrossFormat decodes Broadlink codes and re-encodes as Tuya,
// comparing against the golden reference.
func TestBroadlinkToTuya_CrossFormat(t *testing.T) {
	testFiles := []struct {
		broadlink string
		reference string
	}{
		{"../../testdata/1109.json", "../../testdata/1109_tuya_reference.json"},
		{"../../testdata/1116.json", "../../testdata/1116_tuya_reference.json"},
	}

	blFmt := Format{}
	tuyaFmt := tuyafmt.Format{}

	for _, tf := range testFiles {
		t.Run(tf.broadlink, func(t *testing.T) {
			if _, err := os.Stat(tf.broadlink); os.IsNotExist(err) {
				t.Skipf("Test data not found: %s", tf.broadlink)
			}
			if _, err := os.Stat(tf.reference); os.IsNotExist(err) {
				t.Skipf("Reference data not found: %s", tf.reference)
			}

			srcData, _ := os.ReadFile(tf.broadlink)
			refData, _ := os.ReadFile(tf.reference)

			var srcJSON, refJSON map[string]interface{}
			json.Unmarshal(srcData, &srcJSON)
			json.Unmarshal(refData, &refJSON)

			srcCommands := srcJSON["commands"].(map[string]interface{})
			refCommands := refJSON["commands"].(map[string]interface{})

			var compared, matched int
			var compare func(srcMap, refMap map[string]interface{}, path string)
			compare = func(srcMap, refMap map[string]interface{}, path string) {
				for key, srcVal := range srcMap {
					refVal, ok := refMap[key]
					if !ok {
						continue
					}
					switch sv := srcVal.(type) {
					case string:
						rv, ok := refVal.(string)
						if !ok {
							continue
						}
						compared++

						// Decode Broadlink → timings → Tuya
						timings, err := blFmt.Decode(sv)
						if err != nil {
							t.Errorf("Broadlink decode failed at %s/%s: %v", path, key, err)
							continue
						}
						goTuya, err := tuyaFmt.Encode(timings)
						if err != nil {
							t.Errorf("Tuya encode failed at %s/%s: %v", path, key, err)
							continue
						}

						// Compare raw IR data (decompress both)
						goCompressed, _ := base64.StdEncoding.DecodeString(goTuya)
						refCompressed, _ := base64.StdEncoding.DecodeString(rv)
						goRaw := tuyafmt.Decompress(goCompressed)
						refRaw := tuyafmt.Decompress(refCompressed)

						if bytes.Equal(goRaw, refRaw) {
							matched++
						} else {
							t.Errorf("Raw IR mismatch at %s/%s", path, key)
						}
					case map[string]interface{}:
						if rm, ok := refVal.(map[string]interface{}); ok {
							compare(sv, rm, path+"/"+key)
						}
					}
				}
			}
			compare(srcCommands, refCommands, "")

			t.Logf("Compared %d codes, %d matched", compared, matched)
			if matched != compared {
				t.Errorf("%d/%d codes mismatched", compared-matched, compared)
			}
		})
	}
}

func TestFormat_Decode_EdgeCases(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		expectError bool
		errorText   string
	}{
		{"Empty string", "", true, "empty"},
		{"Invalid base64", "Not!Valid@Base64", true, "invalid base64"},
		{"Too short", "JgA=", true, "too short"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := Format{}
			_, err := f.Decode(tt.input)
			if tt.expectError {
				if err == nil {
					t.Errorf("expected error containing %q, got nil", tt.errorText)
				} else if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tt.errorText)) {
					t.Errorf("expected error containing %q, got: %v", tt.errorText, err)
				}
			} else {
				if err != nil {
					t.Errorf("expected success, got error: %v", err)
				}
			}
		})
	}
}
