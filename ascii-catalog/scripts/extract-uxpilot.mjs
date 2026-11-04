#!/usr/bin/env node
// Extract the effect manifest (settings schema, defaults, presets, editor model)
// from a UX Pilot Labs page. The Next.js RSC payload embeds it as `{"effect": {...}}`.
//
//   node ascii-catalog/scripts/extract-uxpilot.mjs <url|file.html> <outDir>
//
// Behind a proxy on Node 22.21+, set NODE_USE_ENV_PROXY=1 so fetch honours HTTPS_PROXY.
import { readFile, writeFile, mkdir } from "node:fs/promises";
import { join } from "node:path";

const [src = "https://uxpilot.ai/labs/ascii-art-generator", outDir = "."] = process.argv.slice(2);

const html = /^https?:/.test(src)
  ? await (await fetch(src, { headers: { "user-agent": "Mozilla/5.0" } })).text()
  : await readFile(src, "utf8");

// Concatenate every self.__next_f.push([1, "<chunk>"]) string.
let rsc = "";
for (const m of html.matchAll(/self\.__next_f\.push\((\[[\s\S]*?\])\)<\/script>/g)) {
  try {
    const a = JSON.parse(m[1]);
    if (typeof a[1] === "string") rsc += a[1];
  } catch {}
}
if (!rsc) throw new Error("no RSC payload found");

// Walk back from the presets array to the enclosing object that parses as JSON.
const at = rsc.indexOf('"presets":[{"id"');
if (at < 0) throw new Error("no presets array found");
let manifest;
for (let k = at; (k = rsc.lastIndexOf("{", k - 1)) >= 0; ) {
  const obj = tryParseObjectAt(rsc, k);
  if (obj?.presets && obj.settingsSchema) { manifest = obj; break; }
}
if (!manifest) throw new Error("could not isolate manifest object");

const editorKeys = new Set(manifest.editorModel.controls.map((c) => c.key));
const resolved = manifest.presets.map((p) => ({
  id: p.id,
  label: p.label,
  overrides: p.settings,
  resolved: { ...manifest.defaults, look: p.id, ...p.settings },
}));

await mkdir(outDir, { recursive: true });
await writeFile(join(outDir, "manifest.json"), JSON.stringify(manifest, null, 2) + "\n");
await writeFile(join(outDir, "presets.resolved.json"), JSON.stringify(resolved, null, 2) + "\n");
console.log(
  `${manifest.id}@${manifest.version}: ${manifest.presets.length} presets, ` +
    `${Object.keys(manifest.settingsSchema.properties).length} schema keys ` +
    `(${editorKeys.size} exposed in editor), runtime ${manifest.runtimeUrl}`,
);

// Brace-match a JSON object starting at index k (string-aware); null if invalid.
function tryParseObjectAt(s, k) {
  let depth = 0, inStr = false, esc = false;
  for (let i = k; i < s.length; i++) {
    const c = s[i];
    if (inStr) { esc = !esc && c === "\\"; if (!esc && c === '"') inStr = false; continue; }
    if (c === '"') inStr = true;
    else if (c === "{") depth++;
    else if (c === "}" && --depth === 0) {
      try { return JSON.parse(s.slice(k, i + 1)); } catch { return null; }
    }
  }
  return null;
}
