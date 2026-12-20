# Sony Shutter Count Reader

A local, zero-dependency browser page and companion Go CLI for reading mechanical shutter actuations from unedited Sony Alpha / NEX camera exports (`.ARW`, `.JPG`, `.HIF`).

## Why this exists

Sony mirrorless cameras track an exact 32-bit shutter counter internally, never expose it in the camera menus, and bury it inside an obfuscated EXIF MakerNote (`Tag 0x9050`) that photo editors routinely strip on export. To read your own camera's odometer without uploading personal raw files to a third-party website, this tool decodes `Tag 0x9050` locally.

## How to run

### Browser (opens directly from disk or GitHub Pages)

Open [`index.html`](index.html) in any browser and drop any full-size unedited `.ARW`, `.JPG`, or `.HIF` file straight off the SD card. Nothing leaves your machine and there is no file-size cap.

### Go CLI (zero external dependencies)

```sh
go run ./shuttercount path/to/DSC00001.ARW
go run ./shuttercount --hex path/to/DSC00001.ARW
go run ./shuttercount --json path/to/DSC00001.ARW
```

Run unit tests:

```sh
cd shuttercount && go test -v ./...
```

## How Sony encodes it

Sony stores the shutter count inside EXIF MakerNote Tag `0x9050` as a little-endian `uint32`, obfuscated byte-by-byte with a keyless cubic substitution cipher:

- **Encode (camera):** `c = (p³) mod 249` for bytes `p < 249`; bytes `249..255` are unchanged.
- **Decode (reader):** invert that bijection with a 256-byte lookup table `lut[(p³) mod 249] = p` (mathematically `p = (c⁵⁵) mod 249`, since `φ(249) = 164` and `3 × 55 ≡ 1 mod 164`).

Depending on camera generation (per ExifTool's `Sony::Tag9050a/b/c/d` tables), the counter lives at a different byte offset inside the decrypted block:

| Layout | Representative Sony models | Primary offset | Redundant echoes |
| --- | --- | --- | --- |
| `Tag9050a` | NEX, a6000, a7, a7 II, SLT | `0x0032` | — |
| `Tag9050b` | a6100–a6600, a7 III, a7C, a7R II–IV, a9, ZV-E10 | `0x003a` | `0x0050`, `0x019f` |
| `Tag9050c` | a1, a7 IV, a7R V, a7S III, FX3, FX30 | `0x003a` | `0x0050` |
| `Tag9050d` | a6700, a7C II, a7CR, a9 III, a1 II, ZV-E1 | `0x000a` | — |

Pure silent/electronic shutter exposures do not actuate the mechanical curtains and generally do not increment this counter. Straight-out-of-camera `.JPG` and `.HIF` files also keep Tag `0x9050`; `.ARW` is only recommended because editors and phone transfers often strip MakerNotes when re-saving JPEGs.

## How the parser works

Both [`index.html`](index.html) (browser JS using `DataView`) and [`main.go`](main.go) (stdlib-only Go) follow the exact same 5-step pipeline:

1. **Fast-path read with full-file fallback:** Read the first 4 MiB of the file first — EXIF and MakerNotes almost always sit in the first ~100 KiB even on 25–120 MB RAW files, avoiding unnecessary memory copies. If EXIF isn't found in that slice (e.g., a trailing `meta` box in a `.HIF`), automatically fall back to reading the entire file.
2. **Container unwrap (`findTIFF`):**
   - `.ARW` / TIFF: TIFF header (`II*` or `MM*`) starts at byte `0`.
   - `.JPG`: walk JPEG markers to `APP1` (`0xFFE1`) with the `Exif\0\0` prefix; TIFF starts 6 bytes into the payload.
   - `.HIF` / HEIF: detect `ftyp`, then locate the embedded `Exif\0\0` + TIFF header.
3. **IFD pointer walk (`readIFD`):** Parse `IFD0` (grabbing Make `0x010f`, Model `0x0110`, Software `0x0131`, and `ExifIFD` pointer `0x8769`) → parse `ExifIFD` (exposure fields + `MakerNote` `0x927c`) → skip the optional 12-byte `SONY DSC \0\0\0` / `SONY CAM \0\0\0` header if present → parse the Sony MakerNote IFD for EFCS (`0x201a`) and Tag `0x9050`. All MakerNote offsets are resolved relative to the TIFF header base (with a MakerNote-relative fallback if rewritten).
4. **O(1) inverse LUT decryption:** At startup, build the 256-byte inverse table (`lut[(p³) mod 249] = p` for `p < 249`), then map every byte of Tag `0x9050` through it in a single pass.
5. **Model routing & verification:** Match `Model` against the `Tag9050a/b/c/d` table (or infer the layout by checking non-zero/matching offsets for unknown future bodies), read the little-endian `uint32` at the primary offset, and cross-check any echo offsets (`ShutterCount2`, `ShutterCount3`).

## Privacy & publication

Local camera exports (`*.ARW`, `*.JPG`, `*.HIF`, etc.) are ignored by [`.gitignore`](.gitignore) and never committed or published. The GitHub Pages build publishes `shuttercount/index.html` only.
