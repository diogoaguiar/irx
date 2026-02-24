# irx Architecture and Design Decisions

This document explains the structure of the irx codebase, the reasoning behind
key design decisions, and the patterns used for extensibility.

## Package Dependency Graph

The irx project follows a strict bottom-up dependency structure. Lower-level
packages have no knowledge of higher-level ones, and there are no circular
dependencies.

```mermaid
graph BT
    ir["ir/\nTimings type\nPackLE / UnpackLE"]

    format["format/\nEncoder, Decoder, Codec\ninterfaces"]

    protocol["protocol/\nEncoder interface\nmap[string]string params"]

    tuya["format/tuya/\nLZ compress/decompress\nbase64 codec"]

    broadlink["format/broadlink/\n~32.84µs units\nbase64 decoder"]

    raw["format/raw/\nJSON array\ncodec"]

    daikin["protocol/daikin/\nBRC4C160 frames\n2-frame generator"]

    cmd["cmd/irx/\nCLI entry point"]

    tuya --> ir
    tuya -.-> format
    broadlink --> ir
    broadlink -.-> format
    raw --> ir
    raw -.-> format
    daikin --> ir
    daikin -.-> protocol

    format --> ir
    protocol --> ir

    cmd --> tuya
    cmd --> broadlink
    cmd --> raw
    cmd --> daikin

    style ir fill:#2d3436,color:#dfe6e9,stroke:#636e72
    style format fill:#636e72,color:#dfe6e9,stroke:#636e72
    style protocol fill:#636e72,color:#dfe6e9,stroke:#636e72
    style tuya fill:#0984e3,color:#fff,stroke:#0984e3
    style broadlink fill:#00b894,color:#fff,stroke:#00b894
    style raw fill:#636e72,color:#fff,stroke:#636e72
    style daikin fill:#e17055,color:#fff,stroke:#e17055
    style cmd fill:#fdcb6e,color:#2d3436,stroke:#fdcb6e
```

**Solid arrows** represent direct import dependencies (the package calls
functions or uses types from the target). **Dashed arrows** represent interface
satisfaction (the package implements an interface defined in the target, but
does not necessarily import it).

### Layer Summary

| Layer       | Packages                        | Responsibility                    |
|-------------|----------------------------------|-----------------------------------|
| Core        | `ir/`                           | Timing type, byte packing         |
| Interface   | `format/`, `protocol/`          | Contracts for formats + protocols |
| Implementation | `format/tuya/`, `format/broadlink/`, `format/raw/`, `protocol/daikin/` | Concrete encoders/decoders |
| Application | `cmd/irx/`                      | CLI wiring, user interface        |

## Core Abstraction: `ir.Timings`

The central design decision in irx is the choice of `ir.Timings` as the
universal representation:

```go
type Timings []uint16
```

This is a slice of unsigned 16-bit integers, where each element is a duration
in microseconds. Even-indexed elements (0, 2, 4, ...) are marks (carrier
bursts), and odd-indexed elements (1, 3, 5, ...) are spaces (silence).

### Why `[]uint16`

The type was chosen deliberately:

1. **Microsecond precision**: All consumer IR protocols specify timings in
   microseconds. Using microseconds directly avoids conversion errors and
   makes the data immediately comparable to protocol specifications and
   datasheets.

2. **`uint16` range**: The maximum value is 65,535 us (~65.5 ms). The longest
   common IR timing is the inter-frame gap in Daikin (~29.4 ms) and the NEC
   repeat interval (~110 ms, but that is measured start-to-start, not as a
   single space). All single mark/space durations in known protocols fit in
   uint16.

3. **No sign bit**: Unlike ESPHome's convention of positive marks and negative
   spaces, irx uses unsigned values. The mark/space meaning is determined by
   position (even index = mark, odd index = space), not by sign. This avoids
   wasting a bit on sign encoding and matches the natural representation of
   durations.

4. **Direct byte packing**: `uint16` values pack cleanly into `[]byte` via
   `binary.LittleEndian`, which is exactly what the Tuya format needs (its
   wire format is a sequence of uint16 LE values before compression).

5. **Slice, not array**: The length varies by protocol. NEC produces ~67
   timing values; Daikin produces ~357. A slice accommodates both without
   wasted allocation.

### Why Not Other Representations

- **`[]int`**: Wastes memory (8 bytes per value on 64-bit systems vs 2 bytes
  for uint16) and the extra range is never needed.
- **`[]uint32`**: Same waste concern. No protocol needs durations above 65 ms.
- **`[]time.Duration`**: Semantically appealing but practically wasteful
  (8 bytes per value) and cumbersome to serialize.
- **Struct with mark/space fields**: Adds complexity without benefit. The
  alternating convention is simple and universal in IR tooling.

## Format Layer

The format layer converts between `ir.Timings` and platform-specific string
representations.

### String-Based Interface

```go
type Encoder interface {
    Encode(ir.Timings) (string, error)
}

type Decoder interface {
    Decode(string) (ir.Timings, error)
}

type Codec interface {
    Encoder
    Decoder
}
```

Both `Encode` and `Decode` work with strings. This was a deliberate choice:

1. **Every platform serializes to strings**: Tuya uses base64. Broadlink uses
   base64. Pronto uses hex. ESPHome uses YAML (text). Tasmota uses JSON (text).
   The common denominator is string.

2. **CLI-friendly**: The irx CLI reads input from arguments or stdin and writes
   output to stdout. Strings are the natural boundary.

3. **No intermediate `[]byte`**: A format like Tuya involves multiple byte
   transformations (pack LE, compress, base64). Exposing `[]byte` at the
   interface boundary would force callers to decide which intermediate
   representation they want. The string interface lets each format handle its
   full pipeline internally.

### Separate `Encoder` and `Decoder`

The interfaces are split rather than requiring every format to implement both
directions. This reflects reality:

- **Tuya** supports both encoding and decoding (implements `Codec`).
- **Broadlink** currently supports only decoding. The primary use case is
  converting captured Broadlink codes to Tuya format, not the reverse.
- **Raw JSON** supports both (implements `Codec`).

A hypothetical `Codec` requirement would force Broadlink to stub out `Encode`
with an error, which is less honest than simply not implementing the interface.
Go's implicit interface satisfaction means callers that need encoding can
accept an `Encoder`, callers that need decoding can accept a `Decoder`, and
callers that need both can accept a `Codec`.

## Protocol Layer

The protocol layer converts device-specific parameters into `ir.Timings`.

```go
type Encoder interface {
    Encode(params map[string]string) (ir.Timings, error)
}
```

### `map[string]string` Parameters

Protocol parameters are passed as `map[string]string` rather than
protocol-specific structs. This is a deliberate trade-off:

**Advantages**:

1. **Uniform CLI integration**: The CLI can pass arbitrary key=value pairs from
   command-line flags to any protocol encoder without knowing the protocol's
   parameter schema. Adding a new protocol does not require CLI changes.

2. **No type assertion chains**: Without the map, the CLI would need to know
   about `DaikinParams`, `NECParams`, etc. and construct the right struct based
   on a protocol name. The map avoids this entirely.

3. **Each protocol validates its own parameters**: The Daikin encoder knows
   that "mode" is required, "temp" must be 16-32, and "fan" must be
   low/medium/high. It parses and validates from the map, returning clear
   errors. This keeps validation logic where the domain knowledge lives.

**Trade-offs**:

- **No compile-time type safety for parameters**: A typo like "tmeperature"
  instead of "temp" is caught at runtime, not compile time. This is acceptable
  because the CLI is the primary caller, and CLI arguments are inherently
  runtime data.

- **String parsing**: Each protocol must parse its parameters from strings
  (e.g., `strconv.Atoi` for temperature). This is a small amount of
  boilerplate per protocol.

### No `protocol.Decoder`

The protocol package defines only `Encoder`, not `Decoder`. Decoding raw
timings back into protocol parameters (e.g., recognizing that a timing
sequence is a Daikin "cool 23C" command) is a substantially harder problem
involving protocol identification, timing tolerance matching, and byte
parsing. This is useful for analysis tools but is not needed for the primary
use case of generating IR codes for transmission.

If protocol decoding is added in the future, it would be a separate
`Decoder` interface, likely returning `map[string]string` for the same
uniformity reasons.

## Why `convert/` Was Eliminated

The predecessor project (tuya-ir) had a `convert` package:

```go
// Old approach
func BroadlinkToTuya(broadlinkCode string) (string, error) {
    timings, err := codec.DecodeBroadlink(broadlinkCode)
    if err != nil {
        return "", err
    }
    return codec.EncodeTuyaBase64(timings), nil
}
```

This function is a composition of two operations that already exist: decode
from Broadlink, encode to Tuya. The `convert` package added no logic of its
own; it merely called two codec functions in sequence.

Problems with this approach:

1. **Combinatorial explosion**: To support N formats, you need N*(N-1)
   conversion functions (Broadlink-to-Tuya, Tuya-to-Pronto, Broadlink-to-
   Pronto, ...). Each is trivially `decode(input) then encode(result)`.

2. **False abstraction**: The `convert` package suggests that Broadlink-to-Tuya
   conversion is a meaningful unit of work. It is not; it is two independent
   operations composed at the call site.

3. **Obscures the architecture**: The existence of `convert/` hides the fact
   that the system has a clean hub-and-spoke structure with `ir.Timings` at
   the center.

In irx, conversion is simply:

```go
timings, err := broadlink.Format{}.Decode(input)
output, err := tuya.Format{}.Encode(timings)
```

Or in the CLI, where the user specifies `--from broadlink --to tuya`, the
wiring is:

```go
timings, err := decoder.Decode(input)
output, err := encoder.Encode(timings)
```

No `convert` package needed. The composition is explicit and obvious.

## Extensibility Patterns

### Adding a New Format

To add a new format (e.g., Pronto hex):

1. Create `format/pronto/pronto.go`.
2. Define a `Format` struct.
3. Implement `Encode(ir.Timings) (string, error)` and/or
   `Decode(string) (ir.Timings, error)`.
4. Wire it into the CLI.

The format package needs no modification. No interface registration is
required. The new format simply satisfies the existing interfaces by
implementing the right methods.

### Adding a New Protocol

To add a new protocol (e.g., NEC):

1. Create `protocol/nec/nec.go`.
2. Define a `Protocol` struct.
3. Implement `Encode(params map[string]string) (ir.Timings, error)`.
4. Wire it into the CLI.

The protocol package needs no modification.

### The Pattern

Both format and protocol implementations follow the same pattern:

1. A struct type (e.g., `tuya.Format{}`, `daikin.Protocol{}`).
2. Methods on that struct implementing the relevant interface.
3. No constructor needed (zero-value structs are ready to use).
4. No global state (all state is in the method arguments and return values).

The struct types exist primarily for method attachment. They could be replaced
by plain functions, but the struct approach:
- Allows `Codec` (combining `Encoder` + `Decoder`) via Go's interface
  embedding.
- Leaves room for future configuration (e.g., a format struct could carry
  options without changing the interface).
- Follows Go convention for interface satisfaction.

## No Registries in Library Code

irx deliberately avoids the common Go pattern of a global registry where
formats/protocols register themselves via `init()` functions:

```go
// irx does NOT do this:
func init() {
    format.Register("tuya", tuya.Format{})
    format.Register("broadlink", broadlink.Format{})
}
```

Why not:

1. **Hidden dependencies**: Registries that populate via `init()` create
   import-order-dependent behavior and make it unclear which implementations
   are available without reading every package's init function.

2. **Unused code**: If a program only needs Tuya encoding, a registry approach
   still links Broadlink, Pronto, and every other format (because they all
   register in `init()`). With explicit wiring, the binary includes only what
   is imported.

3. **Testability**: Registry-based code is harder to test in isolation because
   tests may inadvertently depend on other packages' init registrations.

4. **Simplicity**: The CLI is the only place that needs to map a format name
   to an implementation. A simple switch statement or map literal in the CLI
   code is sufficient and transparent:

   ```go
   switch formatName {
   case "tuya":
       return tuya.Format{}, nil
   case "broadlink":
       return broadlink.Format{}, nil
   case "raw":
       return raw.Format{}, nil
   }
   ```

   This is explicit, debuggable, and requires no framework.

Library code (the `format/` and `protocol/` packages) stays clean:
implementations know nothing about each other, and the interface packages
define contracts without managing instances.

## Summary

The architecture of irx can be summarized in three principles:

1. **`ir.Timings` is the universal currency**: Every format and protocol
   converts to/from this single type. There are no format-to-format shortcuts.

2. **Interfaces define contracts, implementations are independent**: The
   `format.Encoder`, `format.Decoder`, and `protocol.Encoder` interfaces are
   minimal. Implementations satisfy them implicitly. No registration required.

3. **Composition happens at the edges**: The CLI (or any application) wires
   together the format and protocol implementations it needs. The library
   packages remain decoupled and independently testable.
