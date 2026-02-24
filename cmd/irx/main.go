// Command irx is a generic IR toolkit for encoding, decoding, and converting
// infrared remote control signals across formats and protocols.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/diogoaguiar/irx/format"
	"github.com/diogoaguiar/irx/format/broadlink"
	"github.com/diogoaguiar/irx/format/raw"
	"github.com/diogoaguiar/irx/format/tuya"
	"github.com/diogoaguiar/irx/ir"
	"github.com/diogoaguiar/irx/protocol"
	"github.com/diogoaguiar/irx/protocol/daikin"
)

var decoders = map[string]format.Decoder{
	"tuya":      tuya.Format{},
	"broadlink": broadlink.Format{},
	"raw":       raw.Format{},
}

var encoders = map[string]format.Encoder{
	"tuya": tuya.Format{},
	"raw":  raw.Format{},
}

var protocols = map[string]protocol.Encoder{
	"daikin": daikin.Protocol{},
}

const usage = `Usage: irx <command> [args]

Commands:
  convert   Convert an IR code between formats
  encode    Generate an IR code using a protocol
  decode    Decode an IR code to timings or frames

Run 'irx <command> -h' for command-specific help.`

const convertUsage = `Usage: irx convert [options] <code>

  Converts an IR code from one format to another.

Options:
  --from <format>    Source format (required)
  --to <format>      Target format (required)

Formats: tuya, broadlink, raw

Examples:
  irx convert --from broadlink --to tuya "JgBs..."
  irx convert --from tuya --to raw "AAEC..."`

const encodeUsage = `Usage: irx encode <protocol> [options]

  Generates an IR code using a device protocol.

Options:
  --format <format>  Output format (default: tuya)
  Protocol-specific options are passed as --key value pairs.

Protocols:
  daikin    Daikin AC (BRC4C160)
            --mode <mode>  Operating mode (required)
                           Modes: off, cool, heat, fan_only, dry, auto,
                                  off_cool, off_heat, off_fan_only, off_dry, off_auto
            --fan <speed>  Fan speed: low, medium, high (default: low)
            --temp <temp>  Temperature: 16-32 (default: 23)

Examples:
  irx encode daikin --mode cool --fan low --temp 23
  irx encode daikin --mode cool --format raw
  irx encode daikin --mode off`

const decodeUsage = `Usage: irx decode [options] <code>

  Decodes an IR code and displays timing information.

Options:
  --format <format>  Input format (default: tuya)
  --frames           Parse timings into protocol frames

Formats: tuya, broadlink, raw

Examples:
  irx decode --format tuya "AAEC..."
  irx decode --format tuya --frames "AAEC..."
  irx decode --format broadlink "JgBs..."`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(1)
	}

	switch os.Args[1] {
	case "convert":
		cmdConvert(os.Args[2:])
	case "encode":
		cmdEncode(os.Args[2:])
	case "decode":
		cmdDecode(os.Args[2:])
	case "-h", "--help":
		fmt.Println(usage)
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n\n%s\n", os.Args[1], usage)
		os.Exit(1)
	}
}

func cmdConvert(args []string) {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprintln(os.Stderr, convertUsage)
		if len(args) > 0 {
			os.Exit(0)
		}
		os.Exit(1)
	}

	var fromFmt, toFmt, code string

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--from":
			i++
			if i >= len(args) {
				fatal("--from requires a value")
			}
			fromFmt = args[i]
		case "--to":
			i++
			if i >= len(args) {
				fatal("--to requires a value")
			}
			toFmt = args[i]
		default:
			if strings.HasPrefix(args[i], "-") {
				fatal("unknown flag: %s", args[i])
			}
			code = args[i]
		}
	}

	if fromFmt == "" {
		fatal("--from is required")
	}
	if toFmt == "" {
		fatal("--to is required")
	}
	if code == "" {
		fatal("no IR code provided")
	}

	dec, ok := decoders[fromFmt]
	if !ok {
		fatal("unknown source format: %s (available: %s)", fromFmt, formatList(decoders))
	}
	enc, ok := encoders[toFmt]
	if !ok {
		fatal("unknown target format: %s (available: %s)", toFmt, formatList(encoders))
	}

	timings, err := dec.Decode(code)
	if err != nil {
		fatal("decode error: %v", err)
	}

	result, err := enc.Encode(timings)
	if err != nil {
		fatal("encode error: %v", err)
	}

	fmt.Println(result)
}

func cmdEncode(args []string) {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprintln(os.Stderr, encodeUsage)
		if len(args) > 0 {
			os.Exit(0)
		}
		os.Exit(1)
	}

	protoName := args[0]
	proto, ok := protocols[protoName]
	if !ok {
		fatal("unknown protocol: %s (available: %s)", protoName, protoList())
	}

	outputFormat := "tuya"
	params := make(map[string]string)

	for i := 1; i < len(args); i++ {
		if args[i] == "--format" {
			i++
			if i >= len(args) {
				fatal("--format requires a value")
			}
			outputFormat = args[i]
			continue
		}
		if strings.HasPrefix(args[i], "--") {
			key := strings.TrimPrefix(args[i], "--")
			i++
			if i >= len(args) {
				fatal("--%s requires a value", key)
			}
			params[key] = args[i]
			continue
		}
		fatal("unexpected argument: %s", args[i])
	}

	enc, ok := encoders[outputFormat]
	if !ok {
		fatal("unknown output format: %s (available: %s)", outputFormat, formatList(encoders))
	}

	timings, err := proto.Encode(params)
	if err != nil {
		fatal("encode error: %v", err)
	}

	result, err := enc.Encode(timings)
	if err != nil {
		fatal("format error: %v", err)
	}

	fmt.Println(result)
}

func cmdDecode(args []string) {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprintln(os.Stderr, decodeUsage)
		if len(args) > 0 {
			os.Exit(0)
		}
		os.Exit(1)
	}

	inputFormat := "tuya"
	showFrames := false
	var code string

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--format":
			i++
			if i >= len(args) {
				fatal("--format requires a value")
			}
			inputFormat = args[i]
		case "--frames":
			showFrames = true
		default:
			if strings.HasPrefix(args[i], "-") {
				fatal("unknown flag: %s", args[i])
			}
			code = args[i]
		}
	}

	if code == "" {
		fatal("no IR code provided")
	}

	dec, ok := decoders[inputFormat]
	if !ok {
		fatal("unknown format: %s (available: %s)", inputFormat, formatList(decoders))
	}

	timings, err := dec.Decode(code)
	if err != nil {
		fatal("decode error: %v", err)
	}

	fmt.Printf("Timings (%d values):\n", len(timings))

	if showFrames {
		printFrames(timings)
	} else {
		printTimings(timings)
	}
}

func printTimings(timings ir.Timings) {
	for i, t := range timings {
		label := "mark "
		if i%2 == 1 {
			label = "space"
		}
		fmt.Printf("  [%3d] %s %5d µs\n", i, label, t)
	}
}

func printFrames(timings ir.Timings) {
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

	for fi, frame := range frames {
		fmt.Printf("Frame %d (%d bytes): ", fi, len(frame))
		for _, b := range frame {
			fmt.Printf("%02x ", b)
		}
		fmt.Println()
	}
}

func formatList[T any](m map[string]T) string {
	names := make([]string, 0, len(m))
	for k := range m {
		names = append(names, k)
	}
	return strings.Join(names, ", ")
}

func protoList() string {
	names := make([]string, 0, len(protocols))
	for k := range protocols {
		names = append(names, k)
	}
	return strings.Join(names, ", ")
}

func fatal(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, "Error: "+format+"\n", args...)
	os.Exit(1)
}

// For JSON file conversion support, we need to handle SmartIR files.
// This is kept simple - just recursively convert string values in nested maps.

func convertJSONFile(dec format.Decoder, enc format.Encoder, inputPath, outputPath string) error {
	data, err := os.ReadFile(inputPath)
	if err != nil {
		return fmt.Errorf("read: %w", err)
	}

	var doc map[string]interface{}
	if err := json.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("parse: %w", err)
	}

	if cmds, ok := doc["commands"].(map[string]interface{}); ok {
		converted, err := convertCommands(cmds, dec, enc)
		if err != nil {
			return err
		}
		doc["commands"] = converted
	}

	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}
	out = append(out, '\n')

	if outputPath == "" || outputPath == "-" {
		fmt.Print(string(out))
		return nil
	}

	return os.WriteFile(outputPath, out, 0644)
}

func convertCommands(commands map[string]interface{}, dec format.Decoder, enc format.Encoder) (map[string]interface{}, error) {
	result := make(map[string]interface{})
	for key, value := range commands {
		switch v := value.(type) {
		case string:
			timings, err := dec.Decode(v)
			if err != nil {
				return nil, fmt.Errorf("key %q: decode: %w", key, err)
			}
			encoded, err := enc.Encode(timings)
			if err != nil {
				return nil, fmt.Errorf("key %q: encode: %w", key, err)
			}
			result[key] = encoded
		case map[string]interface{}:
			sub, err := convertCommands(v, dec, enc)
			if err != nil {
				return nil, err
			}
			result[key] = sub
		default:
			result[key] = v
		}
	}
	return result, nil
}

