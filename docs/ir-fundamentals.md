# How IR Communication Works

This document covers the physics and signal processing behind infrared remote
control communication. Understanding these fundamentals is essential for working
with IR protocols, debugging signal issues, and building reliable IR blaster
integrations.

## IR LED Physics

Consumer IR remote controls use infrared light-emitting diodes (LEDs) that
emit radiation at wavelengths between **940 nm and 950 nm**, placing them
firmly in the near-infrared region of the electromagnetic spectrum. This
wavelength is invisible to the human eye, which perceives light roughly
between 380 nm (violet) and 700 nm (red).

Key physical properties:

- **Wavelength**: Most IR remotes use 940 nm or 950 nm LEDs. Receivers are
  tuned with bandpass filters centered on these wavelengths.
- **Directionality**: IR LEDs have a beam angle, typically 20-60 degrees. The
  signal weakens rapidly outside this cone, which is why you generally need to
  point a remote at the device.
- **Line of sight**: Unlike radio-frequency signals (Wi-Fi, Zigbee, Z-Wave),
  IR cannot pass through walls or opaque objects. It can, however, bounce off
  walls and ceilings, which is how some IR blasters achieve room-wide coverage
  despite the directionality constraint.
- **Range**: Typical consumer remotes achieve 5-10 meters. IR blasters with
  higher-power LEDs or multiple emitters can reach further.

## Carrier Modulation

A naive approach to IR communication would be to simply turn the LED on for a
"1" and off for a "0". This fails in practice because the environment is
flooded with infrared radiation from sunlight, incandescent bulbs, body heat,
and other sources. A receiver using raw DC detection would be overwhelmed by
noise.

The solution is **carrier modulation**: instead of holding the LED steadily on,
the transmitter rapidly switches it on and off at a fixed frequency, creating a
burst of pulses. The receiver uses a bandpass filter tuned to that frequency to
reject everything else.

### The 38 kHz Standard

The most common carrier frequency is **38 kHz** (period of ~26.3 us). This
frequency was chosen as an engineering compromise:

- **High enough** to be well above the flicker frequencies of ambient light
  sources (fluorescent lights at 50/60 Hz, etc.).
- **Low enough** that inexpensive LEDs and photodiodes can respond quickly
  enough, and the silicon bandpass filters are straightforward to implement.
- **38 kHz specifically** because early Vishay TSOP-series IR receiver modules
  were designed around this frequency and became an industry standard.

Some protocols deviate:

| Protocol | Carrier Frequency |
|----------|-------------------|
| NEC      | 38 kHz            |
| Daikin   | 38 kHz            |
| RC5/RC6  | 36 kHz            |
| Sony SIRC| 40 kHz            |
| Sharp    | 38 kHz            |

Receivers have some bandwidth tolerance (typically +/- 2-3 kHz), so a 38 kHz
receiver can usually decode 36 kHz and 40 kHz signals, just with reduced
sensitivity and range.

### Duty Cycle

During a carrier burst, the LED does not spend equal time on and off. The
**duty cycle** is the fraction of each carrier period that the LED is actually
emitting. Typical values are **25-33%** (one-quarter to one-third of the
period).

A lower duty cycle:
- Reduces average power consumption (important for battery-powered remotes).
- Reduces heat dissipation in the LED.
- Allows higher peak current, which increases instantaneous brightness and
  therefore range, without exceeding the LED's average power rating.

At 38 kHz with a 33% duty cycle, the LED is on for approximately 8.8 us and
off for approximately 17.5 us within each carrier cycle.

## The Signal Chain

An IR communication system consists of a transmitter and a receiver with
several processing stages between them.

```mermaid
sequenceDiagram
    participant TX as Transmitter
    participant LED as IR LED
    participant Air as Free Space
    participant PD as Photodiode
    participant BPF as Bandpass Filter
    participant Demod as Demodulator
    participant MCU as Receiver MCU

    TX->>LED: Digital signal<br>(modulated at 38 kHz)
    LED->>Air: IR light pulses<br>(940 nm, modulated)
    Note over Air: + sunlight, lamps,<br>thermal radiation
    Air->>PD: IR light<br>(signal + noise)
    PD->>BPF: Electrical signal<br>(wideband)
    BPF->>Demod: Filtered signal<br>(38 kHz band only)
    Demod->>MCU: Clean digital output<br>(marks and spaces)
```

### Stage by Stage

1. **Transmitter MCU**: The microcontroller in the remote generates the
   protocol timing pattern and modulates it onto the carrier frequency. It
   drives a transistor that switches the IR LED.

2. **IR LED**: Converts electrical pulses into infrared light. During a "mark"
   (carrier burst), the LED switches on and off at 38 kHz. During a "space"
   (silence), the LED stays off entirely.

3. **Free space propagation**: The IR light travels through air. Along the way,
   it mixes with ambient IR from every other source in the environment.

4. **Photodiode**: Converts incoming IR light back into an electrical current.
   At this stage, the signal is buried in noise from ambient sources.

5. **Bandpass filter**: An analog filter (integrated into receiver modules like
   the TSOP38238) that passes only signals near 38 kHz and rejects DC bias from
   ambient light and other frequencies. This is the critical stage that makes
   modulated IR work despite ambient noise.

6. **Demodulator / envelope detector**: Extracts the envelope of the 38 kHz
   burst. Where there was a burst of 38 kHz pulses, the output goes low (active
   low is the convention for most IR receivers). Where there was silence, the
   output goes high.

7. **Receiver MCU**: Reads the demodulated digital signal, measures the
   durations of the marks and spaces, and decodes them according to the expected
   protocol.

## Marks and Spaces

After demodulation, the IR signal is reduced to a sequence of two states:

- **Mark** (burst): The IR LED is modulated at the carrier frequency. The
  receiver sees this as an active period. The duration of the mark is measured
  in microseconds.
- **Space** (silence): The IR LED is completely off. The receiver sees this as
  an inactive period. Again, measured in microseconds.

An IR transmission is therefore a sequence of alternating mark and space
durations:

```
[mark₀, space₀, mark₁, space₁, mark₂, space₂, ...]
```

The first element is always a mark (a transmission begins with the LED turning
on). The sequence typically ends with a final mark (a "trail" or "stop" bit)
that has no following space.

For example, the beginning of a Daikin AC signal:

```
[5025, 2132, 427, 670, 427, 1736, 427, 670, ...]
 mark  space mark space mark space mark space
 ^^^^^^^^^^^
   header     data bits...
```

The 5025 us mark followed by the 2132 us space is the header that tells the
receiver "a Daikin frame is starting." The subsequent shorter marks (427 us
each) carry data bits, with the information encoded in the space durations
(670 us = "0", 1736 us = "1").

### Timing Representation in irx

In the irx project, this concept is captured directly as the core type:

```go
// Timings represents a sequence of alternating mark/space durations
// in microseconds. Index 0 is a mark (IR LED on), index 1 is a space
// (IR LED off), and so on.
type Timings []uint16
```

The `uint16` type accommodates durations up to 65,535 us (about 65 ms), which
is sufficient for all known consumer IR protocols. The longest common duration
is the inter-frame gap in multi-frame protocols (e.g., Daikin uses ~29,358 us
between frames), which fits comfortably.

## Why Modulation Matters

To reinforce why all of this complexity exists, consider what happens without
carrier modulation:

1. **Sunlight** contains enormous amounts of IR radiation. A photodiode in
   direct or indirect sunlight would be saturated, unable to distinguish a
   remote's signal from the ambient flood.

2. **Incandescent and halogen bulbs** emit strongly in the IR spectrum. Even
   LED and fluorescent lighting produce some IR, and their electronic drivers
   can create low-frequency IR flicker.

3. **Human bodies** emit IR radiation (peak around 10,000 nm, but the tail
   extends into the near-IR range detectable by silicon photodiodes).

By modulating the signal at 38 kHz, the receiver can use a narrow bandpass
filter to reject everything that is not oscillating at that frequency. Sunlight
is essentially DC from the filter's perspective. Fluorescent flicker at 100/120
Hz is far below the passband. Only a deliberate 38 kHz modulated signal gets
through.

This is conceptually identical to how radio works: AM and FM radio stations
modulate audio onto carrier frequencies in the MHz range so that multiple
stations can coexist and receivers can tune to specific ones. IR remotes
modulate data onto a 38 kHz carrier so that the signal can coexist with ambient
IR noise.

## Further Reading

- [Vishay Application Note 80071 -- IR Data Formats](https://www.vishay.com/docs/80071/dataform.pdf):
  Detailed technical reference from the manufacturer of the most widely used IR
  receiver modules. Covers modulation, AGC, and data format considerations.
- [SparkFun IR Communication Tutorial](https://learn.sparkfun.com/tutorials/ir-communication/all):
  Beginner-friendly introduction with circuit diagrams and Arduino examples.
- [DigiKey -- Understanding the Basics of Infrared Communications](https://www.digikey.com/en/maker/tutorials/2021/understanding-the-basics-of-infrared-communications):
  Practical overview covering components, modulation, and common protocols.
