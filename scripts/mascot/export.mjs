// Run with Node and ImageMagick 7. Optional arguments select one registry key
// and one motion, for example: node scripts/mascot/export.mjs encre surpris
import { execFileSync } from "node:child_process";
import {
  mkdirSync,
  mkdtempSync,
  renameSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import {
  brandIcon,
  cats,
  drawing,
  headDrawing,
  motions,
  portrait,
  svg,
} from "./artwork.mjs";

const output = fileURLToPath(
  new URL("../../webui/static/myaaw-mascot/", import.meta.url),
);
const paintings = fileURLToPath(
  new URL("../../docs/images/mascot/", import.meta.url),
);
const [colorKey, motionKey] = process.argv.slice(2);
const brandOnly = colorKey === "--brand" && !motionKey;
const profilesOnly = colorKey === "--profiles" && !motionKey;
const selected = cats.filter(([key]) => !colorKey || key === colorKey);
if (
  !brandOnly &&
  !profilesOnly &&
  (!selected.length || (motionKey && !Object.hasOwn(motions, motionKey)))
) {
  throw new Error("Unknown mascot color or motion.");
}
const temp = mkdtempSync(join(tmpdir(), "myaaw-frames-"));
const size = 160;

function stillPose(motion) {
  return motion.at(motion.loop ? 0.25 : 1);
}

// Each named SVG view frames one static pose. Reduced-motion users can switch
// expressions without fetching a GIF or a new image for every state.
function stillSheet(cat, compose) {
  const poses = Object.entries(motions).map(([key, motion], index) => {
    const x = index * size;
    const pose = stillPose(motion);
    return `<view id="${key}" viewBox="${x} 0 ${size} ${size}"/><g transform="translate(${x} 0)">${compose(cat, pose)}</g>`;
  });
  return svg(size, size, `0 0 ${size} ${size}`, poses.join(""));
}

function animate(cat, dir, key, motion, compose) {
  const frames = Math.round(motion.seconds * 10);
  const strip = Array.from({ length: frames }, (_, index) => {
    const t = index / (motion.loop ? frames : frames - 1);
    return `<g transform="translate(${index * size} 0)">${compose(cat, motion.at(t))}</g>`;
  }).join("");
  const width = size * frames;
  const source = join(temp, "frames.svg");
  writeFileSync(source, svg(width, size, `0 0 ${width} ${size}`, strip));
  const target = join(dir, `${key}.gif`);
  // Dispose the whole previous pose so a moving ear or paw leaves no trail.
  execFileSync("magick", [
    "-background",
    "none",
    source,
    "-channel",
    "A",
    "-threshold",
    "50%",
    "+channel",
    "+dither",
    "-colors",
    "64",
    "-crop",
    `${size}x${size}`,
    "+repage",
    "-set",
    "delay",
    "10",
    "-set",
    "dispose",
    "Background",
    "-layers",
    "Optimize",
    "-loop",
    motion.loop ? "0" : "1",
    target + ".tmp.gif",
  ]);
  renameSync(target + ".tmp.gif", target);
}

function familySheet() {
  const width = 1040,
    height = 906;
  const cells = cats
    .map((cat, i) => {
      const x = (i % 4) * 244 + 32,
        y = Math.floor(i / 4) * 264 + 76;
      return `<g transform="translate(${x} ${y})">
			<rect width="230" height="250" rx="14" fill="#fffaf0" stroke="#d6ccbc"/>
			<g transform="translate(32 10) scale(1.1)">${drawing(cat, {})}</g>
			<circle cx="38" cy="213" r="8" fill="${cat[2]}"/>
			<text x="57" y="221" font-family="Arial" font-size="25" fill="#322d36">${cat[1]}</text>
		</g>`;
    })
    .join("");
  const page = `<rect width="${width}" height="${height}" fill="#f2ebdf"/>
		<text x="33" y="47" font-family="Arial" font-size="34" font-weight="bold" fill="#322d36">The Myaaw Family</text>${cells}`;
  const source = join(temp, "family.svg");
  writeFileSync(source, svg(width, height, `0 0 ${width} ${height}`, page));
  execFileSync("magick", [
    source,
    "-depth",
    "8",
    "-strip",
    join(paintings, "myaaw-family.png"),
  ]);
}

function exportPaintedProfiles() {
  const profileDir = join(paintings, "profile");
  mkdirSync(profileDir, { recursive: true });
  // Frame the face on the 1254px master canvas, extending above the ear to
  // leave headroom when the square portrait is displayed in a circular mask.
  for (const [pose, frame, suffix] of [
    ["", "840x840+378-138", "-waved"],
    ["sitting", "820x820+365-135", ""],
  ]) {
    const sourceDir = join(paintings, pose);
    for (const [key, name] of cats) {
      const stem = key === "encre" ? "myaaw" : `myaaw-${name.toLowerCase()}`;
      execFileSync("magick", [
        join(sourceDir, `${stem}.png`),
        "-resize",
        "1254x1254",
        "-background",
        "none",
        "-gravity",
        "NorthWest",
        "-extent",
        frame,
        "+repage",
        "-resize",
        "512x512",
        "-depth",
        "8",
        "-strip",
        `PNG32:${join(profileDir, `${stem}${suffix}.png`)}`,
      ]);
    }
  }
}

function exportBrand() {
  const cat = cats.find(([key]) => key === "encre");
  const icon = brandIcon(cat);
  const staticDir = join(output, "..");
  const source = join(output, "favicon.svg");
  const maskableSource = join(temp, "maskable.svg");
  mkdirSync(output, { recursive: true });
  writeFileSync(source, icon);
  writeFileSync(join(staticDir, "favicon.svg"), icon);
  writeFileSync(maskableSource, brandIcon(cat, { maskable: true }));
  for (const [name, pixels, artwork = source] of [
    ["favicon.png", 128],
    ["apple-touch-icon.png", 180],
    ["logo-192x192.png", 192],
    ["logo-512x512.png", 512],
    ["logo-maskable-192x192.png", 192, maskableSource],
    ["logo-maskable-512x512.png", 512, maskableSource],
    ["logo.png", 512],
  ]) {
    const background = name === "apple-touch-icon.png" ? "#fff4df" : "none";
    execFileSync("magick", [
      "-background",
      background,
      artwork,
      "-resize",
      `${pixels}x${pixels}`,
      "-depth",
      "8",
      "-strip",
      join(staticDir, name),
    ]);
  }
  execFileSync("magick", [
    "-background",
    "none",
    source,
    "-define",
    "icon:auto-resize=48,32,16",
    join(staticDir, "favicon.ico"),
  ]);
}

try {
  if (profilesOnly || !colorKey) exportPaintedProfiles();
  if (brandOnly || !colorKey) exportBrand();
  for (const cat of selected) {
    const dir = join(output, cat[0]);
    const headDir = join(dir, "head");
    mkdirSync(headDir, { recursive: true });
    const profile = portrait(cat);
    writeFileSync(join(dir, "profile.svg"), profile);
    if (cat[0] === "encre") {
      // Vite bundles the fallback so it still works if a public image request fails.
      writeFileSync(
        new URL(
          "../../webui/src/lib/images/myaaw-profile.svg",
          import.meta.url,
        ),
        profile,
      );
    }
    writeFileSync(join(dir, "still.svg"), stillSheet(cat, drawing));
    writeFileSync(join(headDir, "still.svg"), stillSheet(cat, headDrawing));
    for (const [key, motion] of Object.entries(motions)) {
      if (motionKey && motionKey !== key) continue;
      if (key === "sitting") {
        writeFileSync(
          join(dir, "still-sitting.svg"),
          svg(
            size,
            size,
            `0 0 ${size} ${size}`,
            drawing(cat, stillPose(motion)),
          ),
        );
      }
      animate(cat, dir, key, motion, drawing);
      animate(cat, headDir, key, motion, headDrawing);
    }
  }
  if (!colorKey && !motionKey) familySheet();
} finally {
  rmSync(temp, { recursive: true, force: true });
}
