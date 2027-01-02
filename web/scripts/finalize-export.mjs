import { readdir, readFile, writeFile } from "node:fs/promises";
import { createHash } from "node:crypto";
import { join } from "node:path";
const out = new URL("../out/", import.meta.url);
const walk = async (dir, prefix = "") => {
  const files = [];
  for (const entry of await readdir(dir, { withFileTypes: true })) {
    const name = prefix + entry.name;
    if (entry.isDirectory())
      files.push(...(await walk(join(dir, entry.name), name + "/")));
    else files.push(name);
  }
  return files;
};
const path = new URL("_next/static/", out);
const assets = [
  "/",
  "/manifest.webmanifest",
  "/icon.svg",
  "/icon-192.png",
  "/icon-512.png",
  "/voice-worklet.js",
  ...(await walk(path.pathname)).map((name) => "/_next/static/" + name),
].sort();
const hash = createHash("sha256");
for (const name of assets) {
  hash.update(name);
  hash.update(
    await readFile(new URL(name === "/" ? "index.html" : name.slice(1), out)),
  );
}
const version = hash.digest("hex").slice(0, 20);
const template = await readFile(
  new URL("../public/sw.js", import.meta.url),
  "utf8",
);
await writeFile(
  new URL("sw.js", out),
  template
    .replace('"gochat-shell-dev"', JSON.stringify("gochat-shell-" + version))
    .replace("/* PRECACHE */ []", JSON.stringify(assets)),
);
console.log("Prepared versioned PWA shell:", version, assets.length, "assets");
