# Sony Shutter Count Reader

A local, zero-dependency browser page and companion Go CLI for reading mechanical shutter actuations from unedited Sony Alpha / NEX camera exports (`.ARW`, `.JPG`, `.HIF`).

## Why this exists

Sony mirrorless cameras track an exact 32-bit shutter counter internally, never expose it in the camera menus, and bury it inside an obfuscated EXIF MakerNote (`Tag 0x9050`) that photo editors routinely strip on export. To read your own camera's odometer without uploading personal raw files to a third-party website, this tool decodes `Tag 0x9050` locally.

## How to run

### Browser (opens directly from disk or GitHub Pages)

Open [`index.html`](index.html) in any browser and drop any full-size unedited `.ARW`, `.JPG`, or `.HIF` file straight off the SD card. Nothing leaves your machine and there is no file-size cap (it reads the EXIF header slice first for speed, falling back to a full scan if metadata sits deeper in the file).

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

1. Locate the TIFF header (directly at offset `0` in `.ARW`, inside `APP1` `Exif\0\0` in `.JPG`, or embedded `Exif\0\0` in `.HIF`).
2. Follow `IFD0` → `ExifIFD` (`0x8769`) → `MakerNote` (`0x927c`) → Sony Tag `0x9050`.
3. Decrypt each byte `c < 249` using the inverse of Sony's forward cipher `c = (p³) mod 249` (equivalently `p = (c⁵⁵) mod 249`, since `3 × 55 ≡ 1 mod φ(249)`). Bytes `249..255` are left unchanged.
4. Read the little-endian `uint32` at the model's `Tag9050` offset (per ExifTool's documented `Sony::Tag9050a/b/c/d` layouts):
   - `Tag9050a` (NEX, a6000, a7/a7II): `0x0032`
   - `Tag9050b` (a6100–a6600, a7III, a7C, a7RII–IV, a9): `0x003a` (echoed at `0x0050` and `0x019f`)
   - `Tag9050c` (a1, a7IV, a7RV, a7SIII, FX3/FX30): `0x003a`
   - `Tag9050d` (a6700, a7CII, a7CR, a9III, a1II): `0x000a`

Pure silent/electronic shutter exposures do not actuate the mechanical curtains and generally do not increment this counter.

## Privacy & publication

Local camera exports (`*.ARW`, `*.JPG`, `*.HIF`, etc.) are ignored by `.gitignore` and never committed or published. The GitHub Pages build publishes `shuttercount/index.html` only.
