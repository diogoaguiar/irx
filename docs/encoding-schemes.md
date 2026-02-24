# IR Encoding Schemes

Once an IR signal has been reduced to a sequence of marks and spaces (see
[IR Fundamentals](ir-fundamentals.md)), the next question is: how are binary
data bits represented using those marks and spaces? This document covers the
three fundamental encoding schemes used by consumer IR protocols.

Every IR encoding scheme must answer the same question: given a sequence of
alternating mark/space durations, how does the receiver determine whether each
bit is a "0" or a "1"? The three main approaches differ in which timing
element carries the information.

## 1. Pulse Distance Encoding

**Used by**: NEC, Daikin, Samsung, Panasonic, LG, and most AC protocols.

In pulse distance encoding (also called space encoding), every mark has the
**same fixed duration**. The information is carried entirely by the **length
of the space** that follows each mark.

- A **short space** after the mark represents a "0".
- A **long space** after the mark represents a "1".

The mark serves only as a timing reference -- a consistent "tick" that
separates the variable-width spaces.

### NEC Example Timings

| Element        | Duration  |
|----------------|-----------|
| Mark (fixed)   | 562.5 us  |
| Space for "0"  | 562.5 us  |
| Space for "1"  | 1,687.5 us|

The "1" space is exactly 3x the "0" space, providing a large timing margin
for reliable detection.

### Daikin Example Timings

| Element        | Duration |
|----------------|----------|
| Mark (fixed)   | 427 us   |
| Space for "0"  | 670 us   |
| Space for "1"  | 1,736 us |

### Bit Encoding Diagram

```mermaid
---
config:
  theme: base
  themeVariables:
    primaryColor: "#1a1a2e"
---
block-beta
  columns 16

  block:header:4
    columns 1
    h1["Pulse Distance Encoding"]
  end

  space:12

  block:bit0:6
    columns 1
    b0title["Bit = 0"]
    b0desc["Short mark + Short space"]
  end

  space:1

  block:bit1:9
    columns 1
    b1title["Bit = 1"]
    b1desc["Short mark + Long space"]
  end

  style header fill:#2d3436,color:#dfe6e9
  style bit0 fill:#0984e3,color:#fff
  style bit1 fill:#00b894,color:#fff
```

The following timing diagram shows how bits are encoded. The top line
represents the IR LED state (high = carrier burst / mark, low = off / space):

```
          Bit "0"           Bit "1"           Bit "0"
        |←------→|      |←-----------→|      |←------→|
    ┌───┐         ┌───┐                 ┌───┐         ┌───┐
    │   │         │   │                 │   │         │   │
────┘   └─────────┘   └─────────────────┘   └─────────┘   └──
    mark   space   mark      space       mark   space   mark
    427µs  670µs   427µs    1736µs       427µs  670µs   427µs

    ← fixed →← variable →
```

### Why Pulse Distance is Popular

Pulse distance encoding is the most widely used scheme because:

1. **Simple decoding**: The receiver only needs to measure space durations.
   The fixed-width marks serve as unambiguous delimiters.
2. **Good noise immunity**: The large ratio between "0" and "1" space durations
   (typically 1:2.5 or 1:3) provides wide timing margins.
3. **Efficient for AC protocols**: AC remotes send long frames (15+ bytes). The
   fixed mark acts as a reliable clock recovery mechanism even in long
   transmissions.

## 2. Pulse Width Encoding

**Used by**: Sony SIRC.

Pulse width encoding is the inverse of pulse distance encoding. Here, every
space has the **same fixed duration**, and the information is carried by the
**length of the mark** (the carrier burst).

- A **short mark** followed by the fixed space represents a "0".
- A **long mark** followed by the fixed space represents a "1".

### Sony SIRC Timings

| Element        | Duration |
|----------------|----------|
| Mark for "0"   | 600 us   |
| Mark for "1"   | 1,200 us |
| Space (fixed)  | 600 us   |

The "1" mark is exactly 2x the "0" mark.

### Bit Encoding Diagram

```
          Bit "0"            Bit "1"             Bit "0"
        |←------→|       |←-----------→|        |←------→|
    ┌────┐        ┌──────────┐          ┌────┐
    │    │        │          │          │    │
────┘    └────────┘          └──────────┘    └────────────
    mark   space     mark       space    mark     space
    600µs  600µs    1200µs      600µs   600µs     600µs

    ← variable →← fixed →
```

### Characteristics

- **Less common** than pulse distance encoding; Sony is the primary user.
- The total bit time varies (1,200 us for "0" vs 1,800 us for "1"), which
  means the overall frame duration depends on the data content. Sony compensates
  by specifying a fixed 45 ms repeat interval measured from the start of each
  transmission.
- Sony SIRC transmits the **least significant bit first** within each field.

## 3. Bi-Phase / Manchester Encoding

**Used by**: Philips RC5, Philips RC6.

Manchester encoding (also called bi-phase encoding) is fundamentally different
from the previous two schemes. Instead of varying the duration of marks or
spaces, it encodes data through the **direction of a transition** at the
midpoint of each bit cell.

Each bit occupies a fixed-width time slot (the "bit cell"). Within that cell:

- A **"0"** is a mark in the first half and a space in the second half
  (high-to-low transition at the midpoint).
- A **"1"** is a space in the first half and a mark in the second half
  (low-to-high transition at the midpoint).

(Note: RC5 uses the convention above. Some Manchester encoding definitions
invert the polarity. The key property is that there is always a transition at
the midpoint of every bit, and the direction of that transition determines the
bit value.)

### RC5 Timings

| Element           | Duration |
|-------------------|----------|
| Bit cell period   | 1,778 us |
| Half-bit period   | 889 us   |
| Carrier frequency | 36 kHz   |

### Bit Encoding Diagram

```
       Bit "0"              Bit "1"              Bit "0"
    |←--------→|         |←--------→|         |←--------→|
    ┌────┐                     ┌────┐         ┌────┐
    │    │                     │    │         │    │
    │    └────────         ────┘    │         │    └────────
    mark  space            space  mark        mark  space
    889µs 889µs            889µs  889µs       889µs 889µs

    high→low               low→high           high→low
    at midpoint            at midpoint        at midpoint
```

### Consecutive Identical Bits

When two consecutive bits have the same value, the transition at the end of
one bit cell and the start of the next combine into a single long mark or
space of double width. When two consecutive bits differ, the bit boundary is
seamless (no transition needed because the midpoint transitions already create
the correct levels):

```
       "0"         "0"         "1"         "1"
    |←------→|  |←------→|  |←------→|  |←------→|
    ┌────┐      ┌────┐           ┌────────────┐
    │    │      │    │           │            │
    │    └──────┘    └───────────┘            └──────
         ↑               ↑            ↑
         double          double       double
         space           space        mark
        (1778µs)        (1778µs)     (1778µs)
```

This is why Manchester-encoded signals produce timing values that are either
1x or 2x the half-bit period (889 us or 1,778 us for RC5), never anything
else.

### Self-Clocking Property

Manchester encoding is **self-clocking**: the guaranteed transition at every
bit midpoint means the receiver can continuously resynchronize its timing. This
makes it highly resistant to clock drift between transmitter and receiver, which
is why it is also used in Ethernet (10BASE-T) and RFID systems.

The trade-off is **lower efficiency**: Manchester encoding requires twice the
bandwidth of pulse distance or pulse width encoding, since every bit cell
contains a transition. For RC5's 14-bit frame at 1,778 us per bit, the total
frame time is about 25 ms -- workable for a short remote control command, but
impractical for the 120+ bit frames used by AC protocols.

## Comparison Summary

| Property               | Pulse Distance        | Pulse Width          | Manchester (Bi-Phase)   |
|------------------------|-----------------------|----------------------|-------------------------|
| Information carrier    | Space duration        | Mark duration        | Transition direction    |
| Fixed element          | Mark                  | Space                | Bit cell width          |
| Bit time (varies?)     | Yes (data-dependent)  | Yes (data-dependent) | No (fixed)              |
| Self-clocking          | No                    | No                   | Yes                     |
| Bandwidth efficiency   | Good                  | Good                 | Poor (2x overhead)      |
| Typical protocols      | NEC, Daikin, Samsung  | Sony SIRC            | RC5, RC6                |
| Suitable for long frames| Yes                  | Yes                  | No (too slow)           |

## Encoding Detection

When reverse-engineering an unknown remote, the encoding scheme can usually be
identified by examining the raw timing data:

1. **If all marks are approximately equal**: Pulse distance encoding. Look at
   the spaces to see two distinct clusters (short = 0, long = 1).
2. **If all spaces are approximately equal**: Pulse width encoding. Look at
   the marks for two distinct clusters.
3. **If there are exactly two timing values** (approximately T and 2T for some
   base period T): Manchester encoding.

Most protocol analysis tools (e.g., `irscrutinizer`, `lirc`) perform this
classification automatically.

## Further Reading

- [SB-Projects IR Remote Control Knowledge Base](https://www.sbprojects.net/knowledge/ir/index.php):
  Comprehensive reference covering all major encoding schemes with timing
  diagrams and protocol details.
- [NXP Application Note AN3053](https://www.nxp.com/docs/en/application-note/AN3053.pdf):
  Technical description of IR remote control encoding, including Manchester
  and pulse distance schemes.
- [Phidgets IR Remote Control Guide](https://www.phidgets.com/docs/IR_Remote_Control_Guide):
  Practical guide with clear explanations of encoding methods and decoding
  strategies.
