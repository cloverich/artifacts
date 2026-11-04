# ASCII catalogue

Configuration surveys of ASCII, glyph and dither image tools, used as clean-room input for **Shade**, a native Swift/Metal app. Each entry records what the tool exposes: options, ranges, defaults and presets, taken from its own published data where possible. It then gives our first-principles semantics so a fast implementation can be written without the original engine. No third-party runtime code is stored here.

| Tool | Entry | Presets | Notes |
|---|---|---|---|
| UX Pilot ASCII Art Lab | [uxpilot-ascii-art-lab](uxpilot-ascii-art-lab/README.md) | 11 | Settings schema covers four modes (ascii, photo art, dither, shapes); the page exposes two. |

## Refresh an entry

```sh
NODE_USE_ENV_PROXY=1 node ascii-catalog/scripts/extract-uxpilot.mjs https://uxpilot.ai/labs/ascii-art-generator ascii-catalog/uxpilot-ascii-art-lab
```

This needs Node 22+. `NODE_USE_ENV_PROXY` only matters behind an HTTPS proxy. The extractor also accepts a saved `.html` file instead of a URL. It writes `manifest.json` (the page's settings schema, defaults, presets and editor model, verbatim) and `presets.resolved.json` (each preset merged over the defaults). Diff both after a refresh: the manifest carries a `version` field.

Not linked from the Pages index: this is reference data, not a browser artifact.
