# UX Pilot — ASCII Art Lab

Source: <https://uxpilot.ai/labs/ascii-art-generator> (effect `09-dither-ascii-maker` v0.4.1), inspected 2026-11-04.

## Provenance and scope

- **Observed** (`manifest.json`, `presets.resolved.json`): the page's own settings JSON Schema, defaults, presets, editor control list, labels and export formats. These were extracted verbatim from the Next.js RSC payload by `../scripts/extract-uxpilot.mjs`, and the extractor reproduces them exactly.
- **Not inspected:** the render runtime (`assets.uxpilot.ai/.../index.js`). It was deliberately left alone: this is a clean-room spec, and their engine performs poorly anyway. Glyph ramps, kernels and blend maths below are **our first-principles definitions**, not theirs.
- Every "Semantics" cell is inferred from the name, range, label, FAQ copy and screenshots unless marked *observed*. Treat inferred semantics as design decisions for Shade, not facts about UX Pilot.

The runtime declares `animated`, `playback` and `seek`. Exports are `png`, `txt` (ASCII only), `html`, `svg`, `json` (settings) and `prompt` (agent prompt), at scales 1×, 2× and 3×. The only source is an image or video frame (png, jpg or webp, up to 20 MB).

## Pipeline

```
source ─▶ frame (crop ratio, focal x/y, fit) ─▶ adjust (tone/colour/blur/sharpen/invert)
       ─▶ mode renderer ┬ ascii : text grid, one ramp
                        ├ art   : per-cell glyph family over a backdrop (+ glow, tint, RGB split)
                        ├ dither: (engine-only; hidden on this page)
                        └ shapes: (engine-only; hidden on this page)
       ─▶ effects (scanlines, bloom, chroma, vignette, grain, CRT, glitch) ─▶ motion
```

One engine serves several lab pages. The schema has 74 keys and this page's editor exposes 47 of them. Both `dither` and `shapes` stay fully specified in the schema, so they are catalogued below as well.

## Controls

Ranges are *observed* and shown as min…max (default). An *observed* default is the engine default, which equals the **Neon glyphs** preset.

### Frame
| key | label | type / range (default) | Semantics |
|---|---|---|---|
| `crop` | Canvas frame | `orig` `sq`(1:1) `portrait`(4:5) `landscape`(3:2) `wide`(16:9) `story`(9:16) (orig) | Output aspect ratio. |
| `cropX`,`cropY` | Crop position | 0…100 % (50) | Focal point for the crop window. |
| `frameFit` | Picture fit | `contain`(Fit) `cover`(Fill) (contain) | Letterbox vs fill. |

### Looks
| `mode` | Output mode | editor offers `art`(Photo art) `ascii`; schema also has `dither` `shapes` (art) | Selects the renderer. |
|---|---|---|---|

### Adjust (pre-render, applies to every mode)
| key | label | range (default) | Semantics (ours) |
|---|---|---|---|
| `bright` | Brightness | −50…50 (0) | Additive offset, `v + b/100`. |
| `con` | Contrast | −50…60 (15) | Pivot at 0.5: `(v−.5)·(1+c/100)+.5`. |
| `gamma` | Gamma | 40…250 (100) | `v^(100/g)`. |
| `sat` | Saturation | −100…100 (0) | Lerp toward luma; −100 means greyscale. |
| `blur` | Blur | 0…100 (0) | Separable Gaussian, σ scaled to the cell size. |
| `sharpen` | Sharpen | 0…100 (0) | Unsharp mask. |
| `invert` | Invert | bool (false) | `1−v` before glyph mapping. |

### ASCII (`mode = ascii`)
| key | label | range (default) | Semantics (ours) |
|---|---|---|---|
| `charset` | Character set | `standard` `detailed` `blocks` `minimal` `binary` `braille` `matrix` `custom` (standard) | The ramp. Our ramps are listed below. |
| `custom` | Custom characters | text ≤ 40 chars (`.:uxpilot@`) | User ramp, dark → light as typed. |
| `csize` | Character size | 5…24 px (10) | Cell height, so `rows = H / csize`. |
| `aspect` | Character width | 40…100 % (60) | Cell width = `csize·aspect/100`. 60 % ≈ the monospace advance. |
| `edges` | Edge detail | 0…100 % (0) | Sobel on the cell grid. Above a threshold, swap in `- | / \` by gradient angle; the percentage is the mix or threshold. |
| `weight` | Weight | `400` `600` `800` (600) | Font weight of the glyph atlas. |
| `acolor` | Character color | `mono`(One color) `original` (mono) | Glyph fill: `aFg`, or the cell's mean RGB. |
| `aFg` / `aBg` | Characters / Background | hex (`#E9E4FF` / `#130537`) | Ink and ground. |

### Photo art (`mode = art`)
FAQ (*observed*): "each cell becomes a glyph from one of 8 styles, drawn over a black, blurred or photo backdrop, with optional glow", and it "keeps the picture's own colors".

| key | label | range (default) | Semantics (ours) |
|---|---|---|---|
| `art` | Style | editor: `characters` `blocks` `mixed` `lines` `diagonal` `cross` `diamond` `braille`. Schema also lists `dots` `pixel` `mosaic` `bricks` `voxel` `disco` `bulb-grid` `print-screen` `ink-lines` `heat-map` `sorted-bands` `broken-video` `glass-panels` `triangle-mesh` `contour-lines` `light-grid` `refracted-glass` `ink-poster` (characters) | Glyph family per cell. Luma picks the glyph or size; the cell's RGB colours it. |
| `artCell` | Cell | 4…48 px (16) | Grid pitch. |
| `artTile` | — (hidden) | `square` `wide` `tall` (square) | Cell aspect. |
| `artCoverage` | Coverage | 0…100 % (100) | Fraction of eligible cells drawn. Thinning is seeded by `artSeed`. |
| `artDark` | Dark cutoff | 0…100 % (32) | Cells with luma below this stay empty. This produces the empty water in the jellyfish screenshot. |
| `artContrast` / `artBright` | — | −100…200 (96) / −100…100 (0) | Tone curve for glyph *selection*, separate from Adjust. |
| `artUniformity` | — (hidden) | 0…100 (76) | 100 = every glyph the same size; 0 = size fully luma-modulated. |
| `artSeed` | — (hidden) | number (1) | RNG seed for coverage and mixed-glyph choice. |
| `artOpacity` | Opacity | 0…100 % (100) | Glyph layer alpha. |
| `artBlend` | Blend | `auto` `source-over` `overlay` `color-dodge` `screen` `lighter`(Add) (auto) | Glyph layer over the backdrop. `auto` means Add on dark backdrops and Normal otherwise. |
| `artBackdrop` | Backdrop | `blur` `photo` `black` `none` (black) | Layer under the glyphs. |
| `artBlur` | Backdrop blur | 0…40 px (7) | σ for `blur`. |
| `artBackdropOpacity` | Backdrop opacity | 0…100 % (100) | |
| `artGlow` | Glow | 0…100 % (70) | Blurred copy of the glyph layer, added back. |
| `artBloomThreshold` | — (hidden) | number (62) | Luma gate for glow. |
| `artSplit` | RGB split | 0…10 px (0) | Per-channel x offset of the glyph layer. |
| `artTint` / `artTintAmount` / `artTintBlend` | Tint | hex `#FF5A1F` / 0…100 % (0) / `soft-light` `overlay` `multiply` `screen` `color` | Colour grade over the result. |
| `artInk` | — (hidden) | `signature` `photo` `tint` (signature) | Glyph colour source: curated ramp, photo RGB, or tint. |
| `artAngle` / `artStrength` | — (hidden) | 0…360 (0) / 0…100 (50) | Stroke angle and weight for `lines`, `diagonal` and `ink-lines`. |

### Dither (`mode = dither`, hidden on this page)
| key | range (default) | Semantics (ours) |
|---|---|---|
| `algo` | `fs` `atkinson` `jjn` `stucki` `burkes` `sierra` `sierralite` (error diffusion) · `bayer2` `bayer4` `bayer8` (ordered) · `blue` (blue-noise threshold) · `halftone` · `random` · `threshold` (atkinson) | Standard published kernels and matrices. |
| `px` | 1…12 (2) | Dither pixel size (downsample factor). |
| `strength` | 0…100 (100) | Error multiplier (diffusion) or threshold amplitude (ordered). |
| `serp` | bool (true) | Serpentine scan for error diffusion. |
| `pal` | `1bit` `mono` `duotone` `gray` `original` `gameboy` `sepia` `terminal` `blueprint` `cga` `pico8` `riso` `neon` (1bit) | Quantisation palette. |
| `levels` | 2…8 (2) | Levels per channel for `gray` and `original`. |
| `ink` / `paper` | hex (`#111111` / `#F4F1EA`) | Two-colour palettes. |

### Shapes (`mode = shapes`, hidden on this page)
| key | range (default) | Semantics (ours) |
|---|---|---|
| `shape` | `pixel` `dots` `squares` `lines` `cross` `diamond` (dots) | Halftone screen element; luma sets the size. |
| `cell` | 4…28 (10) | Screen pitch. |
| `gap` | 0…60 (10) | % of the cell kept empty at full size. |
| `scolor` | `mono` `original` (mono) | Element colour. |

### Effects (post)
| key | label | range (default) | Semantics (ours) |
|---|---|---|---|
| `scan` | Scanlines | 0…100 % (0) | Darken alternate rows, or every `csize` rows. |
| `bloom` | Bloom | 0…100 % (35) | Threshold, then a dual-Kawase down/up chain, added back. |
| `chroma` | Chromatic split | 0…100 % (0) | Radial R/B offset. |
| `vig` | Vignette | 0…100 % (0) | Radial darken. |
| `grain` | Grain | 0…100 % (0) | Per-frame hashed noise. |
| `crt` | CRT | 0…100 % (0) | Barrel distortion plus mask. |
| `glitch` | Glitch | 0…100 % (0) | Seeded horizontal slice offsets. |

### Motion
| key | range (default) | Notes |
|---|---|---|
| `animate` | bool (true) | |
| `speed` | 0…100 % (40) | |
| `amount` | 0…100 % (50) | |
| `anim` | `none`(Still) `flicker` `ripple` `scan` (none) | Labels *observed*. The FAQ says "Flicker, Ripple or Scan motion". The editor exposes only `animate`, `speed` and `amount`. |

## Presets (*observed*)

Presets are sparse overrides. `presets.resolved.json` shows each one applied on top of the defaults. We have **not verified** whether the app layers a preset on the defaults or on the current state. Every preset resets `art`, `artCell`, `artGlow`, `artBackdrop` and `bloom`, which hints at the current state; Shade should apply presets on top of the defaults.

**Photo art (`mode: art`)**. Unlisted keys use the defaults above, notably `artDark 32`, `artContrast 96`, `artUniformity 76`, `artInk signature`, `con 15`.

| Preset | `art` | `artCell` | `artGlow` | `artBackdrop` | `bloom` |
|---|---|---|---|---|---|
| Neon glyphs (= defaults) | characters | 16 | 70 | black | 35 |
| Block glyphs | blocks | 12 | 0 | blur | 0 |
| Glyph mix | mixed | 12 | 0 | blur | 0 |
| Braille photo | braille | 12 | 0 | blur | 0 |
| Photo ASCII | characters | 12 | 0 | blur | 0 |
| Line screen | lines | 12 | 0 | blur | 0 |
| Diagonal hatch | diagonal | 12 | 0 | blur | 0 |

**ASCII (`mode: ascii`)**. Shared defaults: `aspect 60`, `edges 0`, `weight 600`, `con 15`, `gamma 100`.

| Preset | `charset` | `csize` | `acolor` | `aFg` | `aBg` | `bloom` | other |
|---|---|---|---|---|---|---|---|
| Neon ASCII | detailed | 8 | original | — | `#07070F` | 45 | `sat 40` |
| Matrix rain | matrix | 12 | mono | `#39FF88` | `#000000` | 35 | |
| Terminal | standard | 10 | mono | `#39FF88` | `#021A0A` | 20 | `scan 25` |
| Braille | braille | 8 | mono | `#E9E4FF` | `#130537` | 0 | |

The supplied jellyfish screenshot (colour glyphs on black with glow) is **Neon glyphs** in Photo-art mode, not `ascii` mode. The glyphs visible in it (`= + x o % & # W M @`) are the only direct evidence of their `characters` ramp.

## Shade priorities

The owner's favourites, in build order: **Neon glyphs** (Photo art), **Neon ASCII**, **Matrix rain** and **Terminal**. Shade needs both renderers, Photo art and ASCII.

The notes below come from owner-supplied screenshots of UX Pilot output, inspected 2026-11-04. The screenshots are not stored here. Each note is what the render shows, and each implication is ours.

| Preset | Seen in output | Implication for Shade |
|---|---|---|
| Neon glyphs | About 10 glyphs, roughly sparse → dense `+ = x o % & # W M @`, in a slab-serif monospace face, all at one size. Below-cutoff cells are **empty**, so the background is pure black and subjects float. The outermost cells are sparse and thinned, not drawn as faint glyphs. Colour: dim cells cool blue/violet, bright cells warm orange → cream, peaks near white with a soft halo. | The cutoff (`artDark`) and thinning (`artCoverage`/`artUniformity`) carry the look. Model ink as photo RGB, lifted toward a luma-driven gradient (cool → warm → white) for the `signature` ink, then glow from a luma-gated pass. A short ramp is better than a long one here. |
| Neon ASCII | Dense, **every cell drawn**: dark regions use thin glyphs (`( ) [ ] / \ \| { } ~ -`) instead of spaces. Letters `hkbdpq ZO0QLCJUYX zcvunxrjft` and `$@B%8&WM#*` appear in mid/high tones, consistent with the classic 70-character Bourke ramp. Saturated photo colour on near-black, with bloom on highlights. | `detailed` = Bourke-style ramp with no luma cutoff. Colour = photo RGB with saturation +40. The texture comes from small cells (8 px) plus colour, not glyph shape. |
| Matrix rain | Half-width katakana plus digits (`ｱ-ﾝ`, `0-9`) and a few symbols. Single green, dark regions **blank**. Mid/bright regions are densely filled, and some glyphs read brighter or bolder. No visible column structure in a still frame. | `matrix` = katakana and digits sorted by coverage, with spaces in the low band. Add per-glyph intensity jitter seeded by `(cell, frame)`, which also drives rain or flicker motion when animated. |
| Terminal | Not pictured. Preset: `standard` ramp, 10 px, `#39FF88` on `#021A0A`, scanlines 25, bloom 20. | Same ASCII path as Matrix rain, with a Latin ramp and the scanline/bloom uber-shader. |

The two renderers share everything up to cell reduction. They differ in three ways:

- **ASCII:** a ramp maps luma to a glyph, every cell is drawn, and there is a single ink or photo colour.
- **Photo art:** a luma cutoff plus thinning decides which cells are drawn, ink comes from a gradient map or the photo, and the glyph layer is composited over a backdrop with glow.

## Clean-room definitions for Shade (ours)

**Ramps.** Derive the order rather than hand-tune it. At atlas build time, rasterise each candidate glyph per (font, weight, cell size) and sort by ink coverage. Then remap the coverages to [0,1], so the ramp is linear in *rendered* density for that exact font. Suggested candidate sets:

| set | candidates |
|---|---|
| standard | `` .:-=+*#%@`` |
| detailed | `` .'`^",:;Il!i><~+_-?][}{1)(\|/tfjrxnuvczXYUJCLQ0OZmwqpdbkhao*#MW&8%B@$`` (Bourke 70) |
| minimal | `` .:`` |
| blocks | `` ░▒▓█`` (or the 2×2 quadrant set `▘▝▀▖▌▞▛▗▚▐▜▄▙▟█` matched by sub-cell pattern) |
| binary | `01` (two-level; luma threshold, not density) |
| braille | U+2800 + 8-bit mask. Threshold each 2×4 sub-cell sample independently: this is spatial detail, not a ramp. |
| matrix | half-width katakana `ｦ-ﾝ` plus digits, coverage-sorted. Add per-column temporal scroll when `anim ≠ none`. |

**Performance shape (Metal).**
1. Ingest: `CVMetalTextureCache` for camera or video (zero copy); `MTKTextureLoader` for stills.
2. Frame and adjust: one compute pass. Blur and sharpen are separable; run them at grid resolution when possible.
3. Grid reduce: area-average the source to a `cols×rows` texture (mip level or an `MPSImageBox` / reduction kernel). From then on, cost scales with *cells*, not pixels.
4. Glyph selection: a compute kernel over cells writes a `cols×rows` texture of `(glyphIndex, rgb)`. Edges use a Sobel on that same small texture.
5. Draw: **one fragment pass**. Per pixel, `cell = floor(uv·grid)` → fetch the glyph index → sample the atlas at `fract(uv·grid)`. No per-glyph draw calls and no `CATextLayer` or `CoreText` at frame time.
6. Bloom and glow: threshold, then a 4–5-level dual-Kawase pyramid; add back.
7. Effects: a single uber-shader with uniforms. Grain, glitch and flicker hash from `(cell, frame, seed)`.
8. Dither: ordered, blue-noise and threshold run fully on GPU. Error diffusion is serial: run it on the CPU at `px`-downsampled resolution (row-serial with SIMD and serpentine scan) or approximate it on GPU with a blue-noise threshold.
9. Text export (`txt` / `html` / `svg`): read back the small glyph-index texture only.

**State model.** One flat `Codable` struct mirroring the schema keys (≈ a MobX store with a single observable object). Presets are `[String: Value]` patches applied over `.defaults`. The render loop reads a snapshot per frame and only rebuilds the atlas when `charset`, `custom`, `weight`, `csize` or `aspect` change.
