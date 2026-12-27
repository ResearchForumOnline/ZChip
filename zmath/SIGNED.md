# Exchanging signed V14 values

A primary V14 word identifies a payload in 0…31. Its bits cannot tell us how
to interpret that payload as a signed value. Use an explicit mapping tag at
each boundary. Both mappings below represent −16…15.

| Tag | Where to use it | Payload for x | +5 | −11 |
| --- | --- | --- | --- | --- |
| `zmath-twos5` | Canonical signed interchange, ZMath `pack5`, `signed5`, `mac`, `zdot` | `x & 31` | 1465 | 12382 |
| `zchip-offset16` | Existing ZCMIND14 format 1 weights, Auto and Server `Pack5` | `x + 16` | 12382 | 1465 |

Each entry in the last two columns is a decimal V14 **word**, not a payload.
All 32 words are valid under either interpretation. Without conversion a
valid +5 can become −11. The wrong sign is invisible to a V14 validity test.

## Exchange rule

* Keep ZCMIND14 format 1 and all existing codebooks unchanged. Format 1
  already defines its signed convention. A successful model load now
  reports `agent.signed_mapping` as `zchip-offset16`.
* For a new signed primary V14 interchange, include both
  `"codebook": "V14"` and `"signed_mapping": "zmath-twos5"`. Reject missing
  or unsupported declarations at an interchange boundary. Do not guess a
  mapping from a histogram. A legacy raw stream needs a convention from its producer.
* Validate a word first, decode the payload, change payload bit 4 and
  re-encode using the primary table. Applying XOR to the packed word
  itself is incorrect. Neither bridge performs error recovery. A negative
  return value in ZMath or a false flag in Go means rejection.
* Do not transcode an unrelated GGUF, unsigned index, role map or F′-524 row.

In [vault.zm](vault.zm), `to_offset16` converts a ZMath word for a Mind model
and `from_offset16` converts one back. Auto and Server implement these as
`FromZMathWord` and `ToZMathWord`. The `inspect` example labels the offset
interpretation. Use `inspect_zmath` for a strict ZMath word.

```sh
zmath call zmath/vault.zm to_offset16 1465
zmath call zmath/vault.zm from_offset16 12382
zmath call zmath/vault.zm to_offset16 0
```

Expect 12382, 1465 and −1 in that order. The [ZMath Code library](https://github.com/ResearchForumOnline/ZMath-Code/tree/main/examples/zchip_signed)
offers the same conversions for a project using `use zchip_signed`.

## What the check measured

The [reproduction script](../zchip-code/research/check_signed.py) asks the
actual ZMath VM for both mappings, tests every 14-bit pattern, then reads
the pinned ZChip Mind file without writing it. The VM supplies a 32-entry
table. Python unpacks the model and compares deterministic row projections
before and after conversion. Both paths multiply by the same stored
float32 row scale. This tests weight interpretation, not chat quality.

| ZChip Mind format 1 | Observed |
| --- | ---: |
| Tensors | 77 |
| Packed weights | 5,623,808 |
| Row projections | 17,330 |
| Different scores when deliberately skipping the conversion | 17,285 |
| Different scores after conversion | **0** |

The deliberate mismatch is a negative control. No current production call
was found that sent old ZCMIND14 words through the wrong decoder.
Both Auto and Server also load a small format-1 fixture in Go and verify
a scaled dot product of −31.5 after conversion.

From the ZChip repository root, with Python 3 and the ZMath 0.1.8 executable,
run the following. The final argument is optional and checks the sibling
ZMath Code library in addition to the ZChip copy.

```sh
python zchip-code/research/check_signed.py /path/to/zmath ../ZMath-Code
go -C zchip-auto test -run SignedV14
go -C zchip-server test -run SignedV14
```

The Windows 0.1.8 run produced score stream SHA-256
`e3bfd2d4848cba48b7978a96e4d487c5cd4b120101950283f9edefac1e735537`.
The script checks the SHA-256 of the model before reading its tensors.
