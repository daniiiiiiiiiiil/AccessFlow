#!/usr/bin/env node
/**
 * Fail when UTF-8 text was decoded as Windows-1251 (mojibake) or contains
 * Unicode replacement characters.
 *
 * The check intentionally scans product text and source, not generated
 * protobuf descriptors (their raw bytes are not user-visible text).
 */
import fs from "node:fs";
import path from "node:path";
import process from "node:process";

const root = path.resolve(import.meta.dirname, "..");
const roots = [
  "activepieces/flows",
  "activepieces/sql",
  "frontend/src",
  "erpnext/custom_app",
  "backend",
  "docs",
  "README.md",
];
const ignoredDirs = new Set(["node_modules", "dist", "vendor", ".git", ".tmp", ".gocache", ".gocache3"]);
const textExt = new Set([".go", ".py", ".ts", ".tsx", ".js", ".mjs", ".json", ".sql", ".md", ".yml", ".yaml", ".sh", ".html"]);
// Common UTF-8 -> CP1251 mojibake bigrams and the Latin-1 variants.
const suspicious = /Р[°Ѓ‚ѓ„…†‡€‰Љ‹ЊЌЋЏђ‘’“”•–—™љ›њќћџѕіє]|С[°Ѓ‚ѓ„…†‡€‰Љ‹ЊЌЋЏђ‘’“”•–—™љ›њќћџѕіє]|в[°Ѓ‚ѓ„…†‡€‰Љ‹ЊЌЋЏђ‘’“”•–—™љ›њќћџѕіє]|Ð.|Ñ.|\uFFFD/g;

const findings = [];

function inspectString(value, label) {
  if (typeof value !== "string") return;
  const matches = value.match(suspicious);
  if (!matches) return;
  findings.push({ label, sample: value.slice(0, 240) });
}

function walkJson(value, label) {
  if (typeof value === "string") inspectString(value, label);
  else if (Array.isArray(value)) value.forEach((item, index) => walkJson(item, `${label}[${index}]`));
  else if (value && typeof value === "object") {
    Object.entries(value).forEach(([key, item]) => walkJson(item, `${label}.${key}`));
  }
}

function scanFile(file) {
  const rel = path.relative(root, file).replaceAll("\\", "/");
  const ext = path.extname(file).toLowerCase();
  if (!textExt.has(ext)) return;
  const text = fs.readFileSync(file, "utf8");
  if (suspicious.test(text)) {
    if (ext === ".json") {
      try { walkJson(JSON.parse(text), rel); } catch { findings.push({ label: rel, sample: "invalid JSON with suspicious bytes" }); }
    } else {
      const line = text.split(/\r?\n/).findIndex((item) => { suspicious.lastIndex = 0; return suspicious.test(item); });
      findings.push({ label: `${rel}:${line + 1}`, sample: text.slice(0, 240) });
    }
  }
  suspicious.lastIndex = 0;
}

function walk(target) {
  const full = path.join(root, target);
  if (!fs.existsSync(full)) return;
  const stat = fs.statSync(full);
  if (stat.isFile()) { scanFile(full); return; }
  for (const entry of fs.readdirSync(full, { withFileTypes: true })) {
    if (entry.isDirectory() && ignoredDirs.has(entry.name)) continue;
    walk(path.join(target, entry.name));
  }
}

for (const target of roots) walk(target);

if (findings.length) {
  console.error(`Mojibake check failed: ${findings.length} suspicious string(s)`);
  for (const finding of findings.slice(0, 20)) {
    console.error(`- ${finding.label}: ${JSON.stringify(finding.sample)}`);
  }
  process.exit(1);
}
console.log("Mojibake check: OK");
