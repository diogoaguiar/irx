# irx — IR Exchange Toolkit

A Go library and CLI for working with infrared remote control signals. Encodes, decodes, and converts IR timing data across protocols and platform formats.

## Features

- **Format conversion**: Convert IR codes between Tuya, Broadlink, and raw JSON formats
- **Protocol encoding**: Generate IR codes for device protocols (Daikin AC)
- **Signal decoding**: Decode IR codes to inspect timings and protocol frames
- **Zero dependencies**: Standard library only

## Install

```bash
go install github.com/diogoaguiar/irx/cmd/irx@latest
```

Or build from source:

```bash
git clone https://github.com/diogoaguiar/irx.git
cd irx
make build    # outputs bin/irx
```

## CLI Usage

### Convert between formats

```bash
# Broadlink to Tuya
irx convert --from broadlink --to tuya "JgBsAaVG..."

# Tuya to raw JSON
irx convert --from tuya --to raw "C6ETVAir..."
```

### Generate IR codes

```bash
# Daikin AC: cool mode, low fan, 23°C
irx encode daikin --mode cool --fan low --temp 23

# Output in raw JSON format
irx encode daikin --mode cool --format raw

# Turn off (preserving cool mode for multi-split)
irx encode daikin --mode off_cool
```

### Decode and inspect

```bash
# Show timing values
irx decode --format tuya "C6ETVAir..."

# Parse into protocol frames
irx decode --format tuya --frames "C6ETVAir..."
```

## Library Usage

```go
import (
    "github.com/diogoaguiar/irx/format/tuya"
    "github.com/diogoaguiar/irx/format/broadlink"
    "github.com/diogoaguiar/irx/protocol/daikin"
    "github.com/diogoaguiar/irx/ir"
)

// Convert Broadlink to Tuya
timings, _ := broadlink.Format{}.Decode(broadlinkBase64)
tuyaCode, _ := tuya.Format{}.Encode(timings)

// Generate Daikin AC code
timings, _ = daikin.Generate("cool", "low", 23)
code, _ := tuya.Format{}.Encode(timings)

// Use the protocol interface
p := daikin.Protocol{}
timings, _ = p.Encode(map[string]string{
    "mode": "cool", "fan": "low", "temp": "23",
})
```

## Architecture

```
ir.Timings ([]uint16 microseconds)
        ↕
┌───────┼───────┐
│       │       │
Tuya  Broadlink Raw    ← Formats (encode/decode to strings)
│
Daikin                  ← Protocols (generate timings from commands)
```

The core type `ir.Timings` is a `[]uint16` of alternating mark/space durations in microseconds. Formats serialize timings to/from platform-specific strings. Protocols generate timings from device commands. See [docs/architecture.md](docs/architecture.md) for design details.

## Supported Formats

| Format    | Encode | Decode | Description |
|-----------|--------|--------|-------------|
| Tuya      | Yes    | Yes    | LZ-compressed base64 for Tuya IR blasters |
| Broadlink | No     | Yes    | Base64 for Broadlink RM series |
| Raw       | Yes    | Yes    | JSON uint16 array for debugging |

## Supported Protocols

| Protocol | Description |
|----------|-------------|
| Daikin   | BRC4C160 AC (cool, heat, fan, dry, auto, mode-specific off) |

## Documentation

The `docs/` directory contains thorough documentation on IR technology:

- [IR Fundamentals](docs/ir-fundamentals.md) — How infrared communication works
- [Encoding Schemes](docs/encoding-schemes.md) — Pulse distance, pulse width, bi-phase
- [Protocol Reference](docs/protocols.md) — NEC, RC5/RC6, Sony SIRC, Daikin
- [Platform Formats](docs/platform-formats.md) — Tuya, Broadlink, Pronto, ESPHome, Tasmota
- [Architecture](docs/architecture.md) — Design decisions and extensibility

## License

MIT
