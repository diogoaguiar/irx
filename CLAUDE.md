# irx — IR Exchange Toolkit

## Project overview

Generic Go library and CLI for working with infrared remote control signals.
Encodes, decodes, and converts IR timing data across protocols and platform formats.

The core abstraction is `ir.Timings` — a `[]uint16` of alternating mark/space
durations in microseconds. All formats and protocols produce or consume this type.

## Architecture

```
ir/              Core Timings type ([]uint16 µs). Leaf dependency, no imports.
format/          Encoder/Decoder/Codec interfaces for format serialization.
format/tuya/     Tuya LZ compression + base64. Used by Tuya IR blasters via MQTT.
format/broadlink Broadlink time-unit encoding + base64. Decode-only currently.
format/raw/      JSON uint16 array. Human-readable, useful for debugging.
protocol/        Encoder interface for device-specific IR code generation.
protocol/daikin/ Daikin BRC4C160 AC protocol (2-frame, LSB-first, pulse distance).
cmd/irx/         CLI binary with convert, encode, decode subcommands.
docs/            IR theory, protocol references, architecture documentation.
testdata/        Golden reference files (SmartIR JSON) for validation.
```

### Dependency rules

- `ir/` has zero dependencies (leaf package)
- `format/*` packages depend only on `ir/`
- `protocol/*` packages depend only on `ir/`
- Formats and protocols NEVER depend on each other
- `cmd/irx/` wires formats and protocols together
- Only `cmd/irx/` maintains registry maps — library code has no registries

## Key conventions

- **No external dependencies** — stdlib only
- **Formats produce/consume strings** — base64, hex, JSON, etc.
- **Protocols produce `ir.Timings`** — the caller chooses the output format
- **Tests live next to code** — `foo_test.go` alongside `foo.go`
- **Golden references in `testdata/`** — binary-exact validation against known-good outputs
- **Interface compliance checks** — every implementation has `var _ format.Codec = Format{}` (compile-time check)
- **Error messages include context** — prefix with package name, e.g., `"tuya: invalid base64"`, `"daikin: missing required parameter: mode"`

## Build and test

```bash
make build    # builds bin/irx
make test     # runs all tests
make clean    # removes bin/

go test ./...                 # run all tests
go test ./format/tuya/        # run tests for a specific package
go test ./protocol/daikin/ -v # verbose output for Daikin tests
go vet ./...                  # static analysis
```

## CLI usage

```bash
# Convert between formats
irx convert --from broadlink --to tuya "<base64>"
irx convert --from tuya --to raw "<base64>"

# Encode device commands
irx encode daikin --mode cool --fan low --temp 23
irx encode daikin --mode cool --format raw

# Decode and inspect
irx decode --format tuya "<base64>"
irx decode --format tuya --frames "<base64>"
```

## Adding a new format

1. Create `format/<name>/<name>.go`
2. Define a `Format struct{}` type
3. Implement `format.Encoder` and/or `format.Decoder`:
   - `Encode(ir.Timings) (string, error)`
   - `Decode(string) (ir.Timings, error)`
4. Create `format/<name>/<name>_test.go` with:
   - Compile-time interface check: `var _ format.Codec = Format{}`
   - Encode/Decode/Roundtrip tests
   - Edge case tests (invalid input, empty input)
   - Cross-format test if applicable (e.g., decode then re-encode via another format)
5. Register in `cmd/irx/main.go` encoder/decoder maps
6. Add documentation to `docs/platform-formats.md`

## Adding a new protocol

1. Create `protocol/<name>/<name>.go`
2. Define a `Protocol struct{}` type
3. Implement `protocol.Encoder`:
   - `Encode(params map[string]string) (ir.Timings, error)`
   - Validate required params, set defaults for optional ones
4. Optionally expose typed convenience functions (e.g., `Generate(mode, fan string, temp int)`)
5. Create `protocol/<name>/<name>_test.go` with:
   - Compile-time interface check: `var _ protocol.Encoder = Protocol{}`
   - Parameter validation tests (missing, invalid, out of range)
   - Default value tests
   - Output validation against known reference data
   - Timing structure tests (header, bit encoding, frame gaps)
6. Register in `cmd/irx/main.go` protocol map
7. Add documentation to `docs/protocols.md`

## Common patterns

```go
// ir.Timings converts freely to/from []uint16
timings := ir.Timings{5025, 2132, 427, 670}
raw := []uint16(timings)

// Format implementations are stateless structs
encoded, _ := tuya.Format{}.Encode(timings)
decoded, _ := tuya.Format{}.Decode(encoded)

// Protocol implementations are stateless structs
timings, _ := daikin.Protocol{}.Encode(map[string]string{
    "mode": "cool", "fan": "low", "temp": "23",
})

// Convert between any two formats
timings, _ := broadlink.Format{}.Decode(broadlinkCode)
tuyaCode, _ := tuya.Format{}.Encode(timings)
```

## Testing philosophy

- **Unit tests** for each function (encoding, decoding, validation)
- **Roundtrip tests** for formats (Encode then Decode returns original)
- **Golden reference tests** against known-good data from real devices
- **Cross-format tests** (decode from one format, encode to another, compare)
- **Interface compliance** checked at compile time
- **Edge cases**: empty input, invalid input, boundary values
