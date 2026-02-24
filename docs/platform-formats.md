# IR Blaster Platform Formats

Once an IR protocol encoder produces a sequence of mark/space timings (see
[Protocols](protocols.md)), those timings must be serialized into a
platform-specific format for the IR blaster hardware to transmit them. Each
platform -- Tuya, Broadlink, Pronto, ESPHome, Tasmota -- uses a different
wire format.

This document describes each format's encoding rules, byte layout, and
trade-offs. The irx project provides `format.Encoder` and `format.Decoder`
implementations that convert between the universal `ir.Timings` representation
and these platform-specific strings.

## Central Concept: IR Timings as the Interchange Format

All platform formats encode the same underlying data: a sequence of
alternating mark/space durations in microseconds. The formats differ only in
how they serialize that sequence (compression, time units, encoding).

```mermaid
flowchart LR
    T["ir.Timings\n[]uint16\n(microseconds)"]

    Tuya["Tuya\nLZ-compressed\nuint16 LE + base64"]
    BL["Broadlink\n~32.84µs units\nvar-length + base64"]
    Pronto["Pronto Hex\n4-digit hex words\nfrequency + burst pairs"]
    ESPHome["ESPHome\nYAML arrays\nESP32 RMT"]
    Tasmota["Tasmota\nJSON commands\nraw encoding"]
    Raw["Raw JSON\nuint16 array\ndebug / interchange"]

    T <--> Tuya
    T <--> BL
    T <--> Pronto
    T <--> ESPHome
    T <--> Tasmota
    T <--> Raw

    style T fill:#2d3436,color:#dfe6e9,stroke:#636e72
    style Tuya fill:#0984e3,color:#fff,stroke:#0984e3
    style BL fill:#00b894,color:#fff,stroke:#00b894
    style Pronto fill:#6c5ce7,color:#fff,stroke:#6c5ce7
    style ESPHome fill:#e17055,color:#fff,stroke:#e17055
    style Tasmota fill:#fdcb6e,color:#2d3436,stroke:#fdcb6e
    style Raw fill:#636e72,color:#fff,stroke:#636e72
```

This diagram reflects the core design principle of irx: `ir.Timings` is the
universal hub, and every format is a spoke that converts to/from it.

## Tuya (Raw/LZ)

Tuya IR blasters (standalone devices and combo Zigbee/IR gateways) use a
proprietary LZ77-based compression scheme.

### Encoding Pipeline

```
ir.Timings → uint16 LE byte stream → LZ compression → base64 string
```

1. **Pack to bytes**: Each `uint16` timing value is written as 2 bytes in
   little-endian order. A signal with N timing values produces 2N bytes.

2. **LZ compression**: The byte stream is compressed using an LZ77 variant
   with an 8 KB (8,192-byte) sliding window. The algorithm uses a
   tag-byte scheme:
   - **Literal block**: High 3 bits = `000`. Low 5 bits + 1 = literal length
     (1-32 bytes). Followed by that many literal bytes.
   - **Distance block**: High 3 bits = length code (1-6 means length + 2,
     i.e., 3-8). If high 3 bits = 7 (all set), an extra byte follows
     encoding `length - 9` (allowing matches up to 265 bytes). Low 5 bits
     are the high bits of the distance. A second byte provides the low 8 bits.
     Distance = `(high << 8 | low) + 1`.

   This compression is effective for IR signals because repeating bit
   patterns (e.g., consecutive "0" bits producing identical mark/space pairs)
   create many matching sequences in the byte stream.

3. **Base64 encode**: The compressed bytes are encoded with standard base64
   (RFC 4648) for transmission over MQTT or Zigbee2MQTT text channels.

### Decoding Pipeline

```
base64 string → base64 decode → LZ decompress → uint16 LE unpack → ir.Timings
```

The decompressor reads tag bytes and either copies literals or replays
matches from the sliding window. The result is the original uint16 LE byte
stream, which is unpacked into `ir.Timings`.

### Key Properties

- **Lossless**: The compression is lossless. Decoded timings are identical to
  the originals.
- **Compact**: Compression ratios of 2:1 to 5:1 are typical for AC signals
  (which have many repeated bit patterns).
- **No header**: The compressed data has no header or magic bytes. The format
  is identified by context (the Tuya integration knows to expect this format).

### Example

A Daikin "cool 23C low fan" command:
- Raw timings: 357 uint16 values = 714 bytes
- LZ compressed: ~200 bytes (varies by content)
- Base64: ~270 characters

## Broadlink

Broadlink IR blasters (RM Mini, RM Pro, RM4) use a binary format with
custom time units.

### Time Unit

Broadlink devices measure time in units of approximately **32.84 microseconds**,
derived from the device's crystal oscillator:

```
1 unit = 269 / 8192 seconds = 32.8369... µs
```

To convert from microseconds to Broadlink units:

```
units = round(microseconds * 8192 / 269 / 1000000)
      = round(microseconds / 32.8369)
```

### Binary Format

The binary payload structure:

| Offset | Size    | Description                              |
|--------|---------|------------------------------------------|
| 0      | 1 byte  | Type identifier (0x26 for IR)            |
| 1      | 1 byte  | Repeat count                             |
| 2-3    | 2 bytes | Payload length (little-endian)           |
| 4+     | N bytes | Timing data (variable-length encoded)    |
| last   | varies  | Trailing 0x0D 0x05 (terminator)          |

### Variable-Length Duration Encoding

Each duration is encoded as either 1 or 3 bytes:

- **Short duration** (< 256 units): 1 byte containing the unit count.
- **Long duration** (>= 256 units): 3 bytes: `0x00` prefix, followed by the
  unit count as a big-endian uint16.

The `0x00` prefix byte is the escape sequence. Since a duration of 0 units is
meaningless (it would be 0 microseconds), `0x00` is unambiguous as an escape.

### Wire Format

```
base64(type + repeat + length_LE + duration_bytes + terminator)
```

The entire binary payload is base64-encoded for storage and transmission.

### Key Properties

- **Lossy**: The ~32.84 us time quantization introduces rounding errors.
  A 562.5 us NEC bit mark becomes `round(562.5 / 32.84) = 17 units = 558 us`,
  an error of 0.8%. This is well within receiver tolerances.
- **No compression**: Unlike Tuya, Broadlink does not compress the timing data.
  Long AC signals produce correspondingly long base64 strings.
- **Decode only in irx**: The irx project currently implements only the
  Broadlink decoder, as the primary use case is converting captured Broadlink
  codes to other formats (particularly Tuya).

## Pronto Hex

The Pronto hex format (also called CCF, Phillips Pronto format) is a
platform-independent IR code representation originally developed for the
Philips Pronto universal remote. It has become a de facto interchange format
supported by many IR tools and databases.

### Structure

A Pronto hex code is a sequence of 4-digit hexadecimal words (16-bit values)
separated by spaces:

```
0000 006D 0022 0000 00AC 00AC 0015 0040 0015 ...
```

| Word(s) | Description                                      |
|---------|--------------------------------------------------|
| 0       | Format type: `0000` = raw (learned), `0100` = raw with repeat |
| 1       | Frequency code: `006D` = 38 kHz (see formula)   |
| 2       | Burst pair count in sequence 1                   |
| 3       | Burst pair count in sequence 2 (repeat section)  |
| 4+      | Burst pairs: mark_duration, space_duration, ...  |

### Frequency Encoding

The carrier frequency is encoded as:

```
frequency_code = 1000000 / (frequency_Hz * 0.241246)
```

For 38 kHz: `1000000 / (38000 * 0.241246) = 109.05 ≈ 0x006D`

To decode: `frequency_Hz = 1000000 / (frequency_code * 0.241246)`

### Time Units

Duration values in Pronto hex are expressed in **carrier periods**, not
microseconds. For a 38 kHz carrier:

```
1 period = 1 / 38000 = 26.316 µs
```

To convert a Pronto duration value to microseconds:

```
microseconds = pronto_value * (1000000 / frequency_Hz)
             = pronto_value * 26.316  (for 38 kHz)
```

### Key Properties

- **Self-describing**: The format includes the carrier frequency, so a single
  Pronto string contains everything needed to reproduce the signal.
- **Human-readable**: The hex format is verbose but easy to inspect and
  manually edit.
- **Widely supported**: IR databases (IRDB, RemoteCentral) commonly store
  codes in Pronto format.
- **No compression**: Very verbose for long signals. A Daikin AC code in
  Pronto hex is several kilobytes of text.

## ESPHome

ESPHome is a firmware framework for ESP8266/ESP32 devices that includes IR
transmitter and receiver components. It uses YAML-based configuration.

### Remote Transmitter Configuration

```yaml
remote_transmitter:
  pin: GPIO4
  carrier_duty_percent: 50%
```

### Raw IR Code

ESPHome represents raw IR codes as YAML arrays of signed integers in
microseconds:

```yaml
- platform: template
  name: "AC Cool 23"
  on_press:
    - remote_transmitter.transmit_raw:
        code: [5025, -2132, 427, -670, 427, -1736, 427, -670]
```

The sign convention:
- **Positive values** = mark (carrier burst)
- **Negative values** = space (LED off)

This is equivalent to `ir.Timings` but with spaces negated for visual
distinction. The alternating pattern is still the same: index 0 is a mark,
index 1 is a space, etc.

### ESP32 RMT Peripheral

On ESP32 targets, ESPHome uses the **RMT (Remote Control Transceiver)**
hardware peripheral. The RMT is a dedicated pulse generator/analyzer with
8 channels, designed specifically for IR remote control and similar protocols.

The RMT converts timing arrays directly into hardware-timed GPIO pulses with
microsecond precision, eliminating timing jitter from software interrupts.
This is particularly important for AC protocols where frame durations can
exceed 100 ms.

### Protocol-Specific Encoding

ESPHome also supports named protocol formats that avoid raw timing arrays:

```yaml
- remote_transmitter.transmit_nec:
    address: 0x1234
    command: 0x56
```

These protocol-specific actions generate the correct timings internally.

### Key Properties

- **YAML-based**: Integrates naturally with ESPHome's configuration-as-code
  approach.
- **Signed convention**: The positive/negative sign distinguishes marks from
  spaces at a glance.
- **Hardware-accurate**: The ESP32 RMT peripheral provides precise timing
  without software overhead.
- **Large code handling**: For long AC codes, ESPHome supports loading raw
  codes from lambda expressions or external data sources to avoid unwieldy
  YAML arrays.

## Tasmota

Tasmota is an open-source firmware for ESP8266/ESP32 devices. Its IR
implementation supports both protocol-specific commands and raw encoding.

### Protocol-Specific Commands

Tasmota can send IR codes using named protocol identifiers:

```json
{"Protocol":"NEC","Bits":32,"Data":"0x20DF10EF"}
```

The firmware includes decoders/encoders for all major protocols (NEC, RC5,
RC6, Sony, Samsung, Panasonic, etc.), based on the IRremoteESP8266 library.

### Raw Encoding

For protocols not directly supported, or for captured signals, Tasmota uses a
raw encoding format:

```json
{"Protocol":"RAW","Bits":0,"Data":"0x00","DataLSB":"0x00","Repeat":0,"RawData":[5025,2132,427,670,427,1736]}
```

The `RawData` array contains unsigned integer durations in microseconds,
alternating between marks and spaces (identical semantics to `ir.Timings`).

### Compact Raw Format

Tasmota also supports a compact raw format that reduces the size of raw codes:

```
0 <frequency> <timings...>
```

Where frequency is in Hz and timings alternate between marks and spaces. A
leading `+` denotes a mark, `-` denotes a space:

```
0 38000 +5025 -2132 +427 -670 +427 -1736 +427 -670
```

### Key Properties

- **JSON-based**: Commands are sent as JSON payloads over MQTT, HTTP, or the
  console.
- **Protocol-aware**: Named protocol support means compact representations for
  standard protocols.
- **IRremoteESP8266 backend**: Tasmota's IR support is built on the
  comprehensive IRremoteESP8266 library, which provides protocol encoding and
  decoding for 100+ protocols.

## Format Comparison

| Property          | Tuya          | Broadlink      | Pronto Hex     | ESPHome        | Tasmota        |
|-------------------|---------------|----------------|----------------|----------------|----------------|
| Time unit         | 1 us (uint16) | ~32.84 us      | Carrier periods| 1 us (int32)   | 1 us (int)     |
| Compression       | LZ77          | None           | None           | None           | None           |
| Wire encoding     | Base64        | Base64         | Hex text       | YAML           | JSON           |
| Frequency info    | None (implied)| In header      | In header      | In config      | In command     |
| Lossless          | Yes           | No (quantized) | Carrier-quantized| Yes          | Yes            |
| Typical AC size   | ~270 chars    | ~1000 chars    | ~3000 chars    | ~2000 chars    | ~2000 chars    |
| irx support       | Encode+Decode | Decode only    | Planned        | Planned        | Planned        |

## Further Reading

- [mildsunrise -- Tuya IR Encoding Scheme](https://gist.github.com/mildsunrise/1d576669b63a260d2cff35fda63ec0b5):
  Reverse-engineered documentation of the Tuya LZ compression format with
  Python implementation.
- [python-broadlink Issue #57 -- IR Data Format](https://github.com/mjg59/python-broadlink/issues/57):
  Community discussion documenting the Broadlink binary format, time units,
  and variable-length encoding.
- [RemoteCentral -- Pronto IR Format](https://www.remotecentral.com/features/irdisp1.htm):
  Authoritative description of the Pronto hex format, frequency encoding, and
  burst pair structure.
- [ESPHome -- Remote Transmitter](https://esphome.io/components/remote_transmitter/):
  Official ESPHome documentation for the remote transmitter component,
  including raw and protocol-specific usage.
- [Tasmota -- IR Communication](https://tasmota.github.io/docs/Tasmota-IR/):
  Tasmota's IR documentation covering protocol commands, raw encoding, and
  MQTT integration.
