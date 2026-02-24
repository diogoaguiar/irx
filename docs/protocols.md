# IR Protocol Reference

This document describes the major IR protocol families in detail. Each section
covers the frame structure, timing parameters, and encoding rules.
Understanding these protocols is necessary for generating IR codes
programmatically (as irx does for Daikin) and for decoding captured signals.

For background on encoding schemes (pulse distance, pulse width, Manchester),
see [Encoding Schemes](encoding-schemes.md).

## NEC Protocol

The NEC protocol is the most widely used IR protocol in consumer electronics.
It was originally developed by NEC Corporation for their products but has been
adopted (and sometimes modified) by hundreds of manufacturers.

### Characteristics

| Property          | Value                         |
|-------------------|-------------------------------|
| Encoding          | Pulse distance                |
| Carrier frequency | 38 kHz                        |
| Bit order         | LSB first                     |
| Frame length      | 32 bits (standard)            |
| Total frame time  | ~67.5 ms                      |

### Frame Structure

A standard NEC frame consists of:

1. **Leader / Header**: 9,000 us mark + 4,500 us space
2. **Address byte**: 8 bits (device address)
3. **Address inverse**: 8 bits (bitwise complement of address)
4. **Command byte**: 8 bits (button/function code)
5. **Command inverse**: 8 bits (bitwise complement of command)
6. **Stop bit**: 562.5 us mark

The inverse bytes provide error detection: the receiver verifies that
`address XOR address_inverse == 0xFF` and likewise for the command.

### Timing Parameters

| Element            | Duration      |
|--------------------|---------------|
| Header mark        | 9,000 us      |
| Header space       | 4,500 us      |
| Bit mark           | 562.5 us      |
| "0" space          | 562.5 us      |
| "1" space          | 1,687.5 us    |
| Total "0" bit time | 1,125 us      |
| Total "1" bit time | 2,250 us      |

### Repeat Codes

When a button is held down, the NEC protocol does not retransmit the full
frame. Instead, it sends a **repeat code** every 110 ms:

- 9,000 us mark + 2,250 us space + 562.5 us stop mark

The shorter header space (2,250 us vs 4,500 us) distinguishes the repeat
code from a new command. This is an important distinction: the repeat code
tells the device "the same button is still pressed" without re-sending the
address and command data.

### Extended NEC

The Extended NEC protocol sacrifices the address inverse byte to expand the
address space from 8 bits to 16 bits. The frame becomes:

1. Header: 9,000 us mark + 4,500 us space
2. **Address low byte**: 8 bits
3. **Address high byte**: 8 bits (was inverse in standard NEC)
4. Command byte: 8 bits
5. Command inverse: 8 bits
6. Stop bit

Error detection is reduced to only the command/command-inverse pair, but the
address space grows from 256 to 65,536 devices.

### NEC Frame Diagram

```
Signal:  ┌─────────┐         ┌┐ ┌┐ ┌┐ ┌┐ ┌┐ ┌┐ ┌┐ ┌┐        ┌┐
         │  9000µs  │ 4500µs  │││││││││││││││││││││││││  ...   ││
─────────┘         └─────────┘└┘└┘└┘└┘└┘└┘└┘└┘└┘└┘└┘└┘        └└──

         |← header →|         |← 8-bit address →|
                               (LSB first)
                                                   ... 24 more bits ...
```

## RC5 Protocol (Philips)

RC5, developed by Philips in the early 1980s, uses Manchester (bi-phase)
encoding. Despite being older, it remains in use and is notable for its
toggle bit mechanism.

### Characteristics

| Property          | Value                         |
|-------------------|-------------------------------|
| Encoding          | Manchester (bi-phase)         |
| Carrier frequency | 36 kHz                        |
| Bit order         | MSB first                     |
| Frame length      | 14 bits                       |
| Bit time          | 1,778 us (889 us half-bit)    |

### Frame Structure

An RC5 frame consists of 14 bits:

| Bits   | Field          | Description                           |
|--------|----------------|---------------------------------------|
| 1-2    | Start bits     | Always "1", "1"                       |
| 3      | Toggle bit     | Alternates with each key press        |
| 4-8    | Address        | 5-bit device address (0-31)           |
| 9-14   | Command        | 6-bit command code (0-63)             |

### The Toggle Bit

The toggle bit is what makes RC5 distinctive. It **alternates between 0 and 1**
each time a button is pressed and released. If you press the "volume up" button
twice, the first press sends toggle=0 and the second press sends toggle=1 (or
vice versa).

This allows the receiver to distinguish between:
- **Holding a button** (same toggle bit in repeated frames): continue the
  action (e.g., keep increasing volume).
- **Pressing again** (different toggle bit): start a new action.

Without the toggle bit, a receiver cannot tell if two identical frames mean
"the user pressed the button twice" or "one press and the repeat arrived late."

### RC6 Protocol

RC6 is the successor to RC5, also by Philips, with several improvements:

- **Pulse distance encoding** with Manchester elements (a hybrid scheme).
- **Mode field**: A 3-bit mode field allows for different protocol variants
  (Mode 0 is the base consumer protocol).
- **Larger address space**: 8-bit address, 8-bit command in Mode 0.
- **Variable length**: Higher modes support 16-bit or 32-bit commands.
- **Leader**: 2,666 us mark + 889 us space (distinctive from RC5).
- **Trailer bit**: A special "trailer" bit after the mode field uses a
  double-width bit cell (2x the normal 444 us half-bit), making it 4x
  the duration of a normal half-bit. This serves as a framing marker.

The toggle bit mechanism is preserved from RC5.

## Sony SIRC Protocol

Sony's SIRC (Serial Infrared Remote Control) protocol uses pulse width
encoding and comes in three frame length variants.

### Characteristics

| Property          | Value                         |
|-------------------|-------------------------------|
| Encoding          | Pulse width                   |
| Carrier frequency | 40 kHz                        |
| Bit order         | LSB first                     |
| Frame lengths     | 12, 15, or 20 bits           |
| Repeat interval   | 45 ms (start to start)        |

### Frame Structure by Variant

**12-bit SIRC**:

| Field    | Bits | Description         |
|----------|------|---------------------|
| Header   | --   | 2,400 us mark + 600 us space |
| Command  | 7    | Function code       |
| Address  | 5    | Device address      |

**15-bit SIRC**:

| Field    | Bits | Description         |
|----------|------|---------------------|
| Header   | --   | 2,400 us mark + 600 us space |
| Command  | 7    | Function code       |
| Address  | 8    | Device address      |

**20-bit SIRC**:

| Field    | Bits | Description         |
|----------|------|---------------------|
| Header   | --   | 2,400 us mark + 600 us space |
| Command  | 7    | Function code       |
| Address  | 5    | Device address      |
| Extended | 8    | Extended data       |

### Timing Parameters

| Element            | Duration  |
|--------------------|-----------|
| Header mark        | 2,400 us  |
| Header space       | 600 us    |
| "0" mark           | 600 us    |
| "1" mark           | 1,200 us  |
| Space (fixed)      | 600 us    |

### Mandatory Repetition

Sony requires that each command be transmitted a **minimum of 3 times**,
spaced 45 ms apart (measured from the start of one frame to the start of the
next). The receiver requires at least 2 matching frames to accept a command,
providing noise immunity. Unlike NEC, there is no special repeat code;
the full frame is retransmitted each time.

## Daikin AC Protocol (BRC4C160)

The Daikin protocol used by BRC4C160 and compatible remotes is substantially
more complex than the entertainment protocols above. AC remotes must
communicate many parameters in a single transmission: power state, operating
mode, target temperature, fan speed, swing position, timers, and more.

### Characteristics

| Property          | Value                         |
|-------------------|-------------------------------|
| Encoding          | Pulse distance                |
| Carrier frequency | 38 kHz                        |
| Bit order         | LSB first within each byte    |
| Frame structure   | 2 frames: 7-byte + 15-byte    |
| Checksum          | Sum of preceding bytes (mod 256)|

### Timing Parameters

| Element            | Duration   |
|--------------------|------------|
| Header mark        | 5,025 us   |
| Header space       | 2,132 us   |
| Bit mark (fixed)   | 427 us     |
| "0" space          | 670 us     |
| "1" space          | 1,736 us   |
| Inter-frame gap    | 29,358 us  |

### Two-Frame Structure

Every Daikin transmission consists of two frames separated by a gap:

**Frame 1 (Preamble)**: 7 bytes. Identifies the protocol and signals the
receiver to prepare for the command frame. The content is mostly static.

**Frame 2 (Command)**: 15 bytes. Contains all the actual AC parameters.

Each frame is preceded by a header (5,025 us mark + 2,132 us space) and
terminated by a trail mark (427 us). Between the two frames is a 29,358 us
gap.

### Command Frame Byte Map (15 bytes)

```mermaid
---
title: Daikin BRC4C160 Command Frame (15 bytes, indices 0-14)
---
packet-beta
  0-7: "0x11 (fixed)"
  8-15: "0xDA (fixed)"
  16-23: "0x17 (fixed)"
  24-31: "0x18 (fixed)"
  32-39: "Extended mode flag"
  40-47: "Power / mode flags"
  48-55: "Aux flags"
  56-63: "Mode code (b0=power)"
  64-71: "Reserved (0x00)"
  72-79: "Reserved (0x00)"
  80-87: "Temperature"
  88-95: "Fan speed"
  96-103: "Reserved (0x00)"
  104-111: "Fixed (0x20)"
  112-119: "Checksum"
```

### Byte-by-Byte Detail

| Byte | Offset | Description                                              |
|------|--------|----------------------------------------------------------|
| 0    | 0x00   | Fixed: `0x11`                                            |
| 1    | 0x01   | Fixed: `0xDA`                                            |
| 2    | 0x02   | Fixed: `0x17`                                            |
| 3    | 0x03   | Fixed: `0x18`                                            |
| 4    | 0x04   | Extended mode flag. `0x00` for normal modes, `0x10` for auto/mode-specific off |
| 5    | 0x05   | Power and mode flags. Bit 5 set = turning off, bit 4 set = powering on. Bit 0 and bit 1 encode mode class |
| 6    | 0x06   | Auxiliary flags. `0x04` for dry/auto modes, `0x00` otherwise |
| 7    | 0x07   | Mode code. Encodes the specific operating mode. Bit 0 = power on |
| 8    | 0x08   | Reserved: `0x00`                                         |
| 9    | 0x09   | Reserved: `0x00`                                         |
| 10   | 0x0A   | Temperature: `(temp_celsius - 9) * 2`. Fixed `0x10` for fan/off/dry |
| 11   | 0x0B   | Fan speed: `0x16` (low), `0x36` (medium), `0x56` (high). Fixed `0x56` for dry, `0x16` for off |
| 12   | 0x0C   | Reserved: `0x00`                                         |
| 13   | 0x0D   | Fixed: `0x20`                                            |
| 14   | 0x0E   | Checksum: sum of bytes 0-13, modulo 256                  |

### Mode Encoding

| Mode     | Byte 4 | Byte 5 | Byte 6 | Byte 7 | Notes              |
|----------|--------|--------|--------|--------|--------------------|
| Off      | 0x00   | 0x43   | 0x00   | 0x00   | Generic power off  |
| Cool     | 0x00   | 0x53   | 0x00   | 0x21   | Bit 0 set = on     |
| Heat     | 0x00   | 0x53   | 0x00   | 0x11   | Bit 0 set = on     |
| Fan Only | 0x00   | 0x43   | 0x00   | 0x01   | Bit 0 set = on     |
| Dry      | 0x00   | 0x03   | 0x04   | 0x71   | Aux flag set       |
| Auto     | 0x10   | 0x73   | 0x04   | 0x31   | Extended flag set  |

### Mode-Specific Off Commands

For multi-split Daikin systems (multiple indoor units sharing one outdoor
unit), the outdoor unit determines the system operating mode based on the
master indoor unit's mode. A generic "off" command may cause the outdoor unit
to change mode, disrupting other units.

Mode-specific off commands solve this by preserving the mode group while
clearing the power bit. They are derived from the base active mode by:

1. Setting the extended flag in byte 4 (OR with `0x10`).
2. Setting the off flag in byte 5 (OR with `0x20`).
3. Clearing the power bit in byte 7 (AND with `0xFE`).

For example, "off_cool" preserves the cooling mode on the Daikin bus while
turning the unit off.

### Preamble Frame

The 7-byte preamble is mostly static:

```
[0x11, 0xDA, 0x17, 0x18, 0x04, 0x00, 0x1E]
```

Byte 4 of the preamble mirrors the extended mode flag from the command frame.
When the command frame uses extended mode (byte 4 != 0x00), the preamble's
byte 4 is adjusted to `0x04 | frame[4]`, and the preamble checksum (byte 6)
is recalculated.

### Checksum Calculation

Both frames use the same checksum algorithm: the last byte is the arithmetic
sum of all preceding bytes, modulo 256 (i.e., the low byte of the sum).

```go
var sum byte
for _, b := range frame[:len(frame)-1] {
    sum += b
}
frame[len(frame)-1] = sum
```

### LSB-First Bit Ordering

Each byte is transmitted least significant bit first. When examining raw
timing data, the first bit transmitted for byte value `0x11` (binary
`00010001`) is bit 0 = 1, then bit 1 = 0, then bit 2 = 0, and so on:

```
Byte 0x11 = 0b00010001

Transmitted order: 1, 0, 0, 0, 1, 0, 0, 0
                   ^                    ^
                  LSB                  MSB
```

This is the same bit ordering used by NEC. Sony SIRC also uses LSB-first.
RC5 uses MSB-first, which is the exception.

## Protocol Comparison

| Property            | NEC        | RC5        | Sony SIRC  | Daikin BRC4C160 |
|---------------------|------------|------------|------------|-----------------|
| Encoding            | Pulse dist.| Manchester | Pulse width| Pulse distance  |
| Carrier (kHz)       | 38         | 36         | 40         | 38              |
| Bit order           | LSB first  | MSB first  | LSB first  | LSB first       |
| Data bits           | 32         | 14         | 12/15/20   | 176 (2 frames)  |
| Error detection     | Inverse bytes| None     | Repetition | Checksum        |
| Repeat mechanism    | Repeat code| Toggle bit | Full resend| N/A (stateful)  |
| Typical use         | TV, audio  | TV, audio  | Sony devices| Air conditioning|

## Further Reading

- [SB-Projects -- NEC Protocol](https://www.sbprojects.net/knowledge/ir/nec.php):
  Definitive NEC protocol timing reference with oscilloscope captures.
- [SB-Projects -- RC5 Protocol](https://www.sbprojects.net/knowledge/ir/rc5.php):
  Complete RC5 and RC6 protocol description with Manchester encoding details.
- [SB-Projects -- SIRC Protocol](https://www.sbprojects.net/knowledge/ir/sirc.php):
  Sony SIRC protocol reference covering all three frame length variants.
- [blafois/Daikin-IR-Reverse](https://github.com/blafois/Daikin-IR-Reverse):
  Reverse engineering documentation for Daikin IR protocols, including byte
  maps and checksum algorithms.
- [crankyoldgit/IRremoteESP8266](https://github.com/crankyoldgit/IRremoteESP8266):
  Comprehensive ESP8266/ESP32 library supporting dozens of AC protocols,
  including detailed Daikin support.
- [Ken Shirriff's IR Blog](https://www.righto.com/search/label/ir):
  Excellent reverse engineering write-ups for many IR protocols, with
  oscilloscope analysis and protocol breakdowns.
- [Linux Kernel RC Protocols](https://docs.kernel.org/userspace-api/media/rc/rc-protos.html):
  Kernel documentation for the rc-core subsystem's protocol implementations,
  useful as a formal reference for NEC, RC5, RC6, and Sony.
