# WSILabs fork of suyashkumar/dicom

This is a **maintained fork** of [`suyashkumar/dicom`](https://github.com/suyashkumar/dicom)
(MIT). It is the DICOM parser of [`wsilabs/wsireader`](https://github.com/wsilabs/wsireader)
and the DICOM-WSM writer and parser of [`wsilabs/wsitools`](https://github.com/wsilabs/wsitools).

## Why this fork exists

It began as a minimal tracking fork. Upstream's v1.1.0 UID dictionary lacked the
HTJ2K and JPEG XL transfer syntaxes, so `dicom.Write` refused them.

Upstream has since stopped merging changes: one PR in 2026, a benchmark fix,
against more than fifty open PRs. The fixes that matter to us sit in unmerged
PRs and other forks, or nowhere. So this fork is where they land. Upstream's
open PRs and issues were last surveyed on 2026-12-29.

## What's changed vs upstream

1. **Transfer-syntax UID dictionary additions** (`pkg/uid/uid_definitions.go`,
   marked `WSILabs fork additions`):
   - High-Throughput JPEG 2000: `…4.201` to `…4.205` (Sup 232; mirrors upstream PR 377).
   - JPEG XL: `…4.110`/`.111`/`.112` (Sup 235).
2. **Module path rebranded** to `github.com/WSILabs/dicom` (`scripts/wsilabs-rebrand.sh`),
   so the fork can be consumed through a remote `go.mod replace`.
3. **Native Pixel Data VR by bit depth** (`element.go`, `v1.1.0-wsilabs.2`).
   `NewElement` gives native Pixel Data OB for 8-bit samples and OW otherwise;
   upstream always uses OW.
4. **OV, SV and UV read and written with a 4-byte length** (`read.go`, `write.go`,
   `pkg/tag/tag.go`, `v1.1.0-wsilabs.3`).
   - Upstream gives these VRs a 2-byte length in Explicit VR. PS3.5 Table 7.1-1
     requires two reserved bytes and a 4-byte length, so any file with an
     Extended Offset Table (7FE0,0001) lost sync after it.
   - Their values are bytes.
   - Cherry-picked from upstream PR 398 (ivancmrad), for upstream issue 390;
     tests in `verylong_test.go`.
5. **Parsing bounded by the input, malformed values as errors** (`v1.1.0-wsilabs.4`):
   twelve commits cherry-picked from [TravvDX/dicom](https://github.com/TravvDX/dicom)
   (Marc Akbar, MIT, October 2026), with authorship kept. `CHANGES.md` is their
   detailed list. In short:
   - a declared length is checked against the bytes left before anything is
     allocated, deflated input included;
   - sequences nest at most 64 deep;
   - native Pixel Data is sized in 64 bits;
   - a Specific Character Set written as UN or OB is read as text;
   - malformed header values return errors instead of panicking;
   - an unknown transfer syntax under `1.2.840.10008.1.2.` is read as Explicit
     VR Little Endian;
   - the JPIP Referenced Deflate syntaxes are inflated;
   - an allocation-capped `FuzzParse`.
6. **`FindElementByTagNested` without a goroutine leak** (`dataset.go`, `.4`).
   - It ranged over `FlatIterator` and returned on a match, so the feeding
     goroutine blocked for good, holding the whole Dataset.
   - It now searches directly, in the same order.
   - For WSILabs/wsireader#205.
7. **Thai and Latin-9 character sets** (`pkg/charset`, `.4`):
   - ISO_IR 166 decodes as TIS-620 (it panicked);
   - ISO_IR 203 decodes as ISO 8859-15 (it was unknown);
   - a name without a decoder is an error, not a panic.
8. **Truncated or malformed input is an error** (`parse.go`, `read.go`, `.4`).
   - Upstream, and TravvDX after it, took any error wrapping `io.EOF` for the
     end of the data set, so a file cut inside a sequence parsed without an
     error. Now only an EOF where the next element would start ends it; else
     `io.ErrUnexpectedEOF`.
   - In encapsulated Pixel Data, a frame or item error, a misplaced tag, an
     undefined-length item or a Sequence Delimitation Item with a length was
     logged and read past. Each is now an error.
   - Still tolerated: a missing final Sequence Delimitation Item, one with a
     nonzero length (never read), and fewer than 8 zero bytes of padding after
     the data set.
   - This differs from upstream on purpose.
9. **Upstream #380** (a benchmark fix, test only), which the fork lacked.
10. **A UN of undefined length read and written as Implicit VR; delimiter lengths
    ignored, 0xFFFF lengths refused** (`read.go`, `write.go`, `.5`).
    - PS3.5 6.2.2 says a UN of undefined length holds Implicit VR Little Endian
      in any transfer syntax. It was read as the file's syntax, so Explicit VR
      files with one, such as a private sequence stored by a node that didn't
      know it, or a standard one from an old dictionary, failed to parse.
    - Item and Sequence Delimitation Items are read as a tag and a 4-byte length
      in every syntax; a nonzero length is ignored, as pydicom does, where it was
      read as a value length.
    - Write writes a UN sequence's contents as Implicit VR Little Endian too, so
      what it writes reads back.
    - A 2-byte length of 0xFFFF is an error, no longer taken for undefined.
    - These match WSILabs/wsireader's header walk (#203).

## Maintaining it

- **No automatic sync.** The weekly upstream-sync workflow was removed on
  2026-12-30: it never opened a PR, and upstream merges almost nothing. Check
  upstream's open PRs and issues by hand from time to time.
- **Each change is small:** one concern, with a test, and listed above with its
  version and the upstream issue or PR it answers.
- **History stays linear:** merge with rebase, and tag `v1.1.0-wsilabs.N` on main.
- **Cherry-pick with authorship kept:** use `git cherry-pick -x` from
  `pull/N/head` or another fork, then rebrand any upstream import paths.
- **Gates for a parser change:**
  - the fork's tests and fuzz targets;
  - wsireader's suite and its DICOM gate, built against the change;
  - a before/after parse of every local DICOM file, done the way wsitools reads
    them.

## Consuming it

wsireader and wsitools require `github.com/WSILabs/dicom` directly and import
its paths:

```
// go.mod
require github.com/WSILabs/dicom v1.1.0-wsilabs.4
```
