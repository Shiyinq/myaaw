# Myaaw mascot exporter

This directory contains the editable source for the Myaaw family sheet, static bot portraits, and animated GIFs. The exporter runs locally with Node.js 22.12 or later and ImageMagick 7. The `magick` executable must be on your path. ImageMagick uses Arial for the names on the family sheet. The full-body paintings are separate ImageGen illustrations. Raised-paw originals live in `docs/images/mascot/`. The `sitting/` subdirectory holds the seated pose with both forepaws on the ground. Each collection uses `myaaw.png` for Myaaw and `myaaw-<name>.png` for other coats. [Design brief and previews](../../docs/mascot/mascot-brief.md)

## Run an export

The exporter code is MIT-licensed. The Myaaw character drawings, including the shapes in `artwork.mjs` and the images the exporter produces from them, are covered by the [name and mascot policy](../../docs/mascot/brand-policy.md). You can reuse the exporter with your own drawings under the [MIT License](../../LICENSE).

Run these commands from the repository root. The exporter writes directly into the project and replaces the files selected by the command.

```sh
# All twelve cats, both GIF framings, all portraits, the family sheet, and brand icons
node scripts/mascot/export.mjs

# Only Myaaw's browser tab, Apple touch, and app icons
node scripts/mascot/export.mjs --brand

# Crop the raised-paw and sitting paintings into profile pictures for all twelve cats
node scripts/mascot/export.mjs --profiles

# Every movement and the portrait for Nilaru, the blue cat
node scripts/mascot/export.mjs bleu

# Only Myaaw's laptop animation, in both framings, and Myaaw's portrait
node scripts/mascot/export.mjs encre typing

# Myaaw finding a missing bracket with a magnifying glass
node scripts/mascot/export.mjs encre debug

# Both GIF framings and the standalone full-body sitting SVG for Ambril
node scripts/mascot/export.mjs ambre sitting

# Both versions of Myaaw catching a firefly
node scripts/mascot/export.mjs encre firefly

# Only Ulvio's thinking animation, in both framings, and Ulvio's portrait
node scripts/mascot/export.mjs violet thinking
```

The first argument is the stored color key, and the second is an optional movement key. A full export also rebuilds the family sheet. You can run `node export.mjs` from this directory with the same arguments.

The coding movements are `review-diff`, `run-tests`, and `debug`. The everyday movements are `stretch`, `read`, `rain`, `firefly`, `wash-face`, and `yarn`. The test and debug sequences play once and hold their final pose. Diff review and the everyday movements loop. [Movement previews](../../docs/mascot/mascot-brief.md#coding-and-everyday-movements)

The expressive reactions use the keys `cry`, `angry`, `wow`, and `love`. Run `node export.mjs encre love` from this directory to regenerate the blushing, heart-filled loop for Myaaw. For example, `node export.mjs rouge angry` from this directory exports Ruzai baring its fangs in both framings.

| Output | Location from the repository root |
| --- | --- |
| Browser tab | `webui/static/favicon.svg` (scalable), `favicon.png` (128 px), and `favicon.ico` (16, 32, and 48 px) |
| iOS Home Screen | `webui/static/apple-touch-icon.png` (180 px, opaque) |
| Installed PWA | `webui/static/logo-192x192.png` and `logo-512x512.png` for ordinary icons. The `logo-maskable-192x192.png` and `logo-maskable-512x512.png` variants leave room around the ears and paw for launcher masks. [Web app manifest](../../webui/static/manifest.webmanifest) |
| Family sheet with character names | `docs/images/mascot/myaaw-family.png` |
| Painted profile pictures | 512 × 512 transparent PNGs in one folder. Seated portraits use the base filename (e.g. `myaaw.png`), and waving portraits add `-waved` (e.g. `myaaw-waved.png`). [Profile pictures](../../docs/images/mascot/profile/) |
| Static profile used in the bot list | `webui/static/myaaw-mascot/<color>/profile.svg` |
| Bundled main portrait for the logo fallback | `webui/src/lib/images/myaaw-profile.svg` (generated with the `encre` portrait) |
| Static poses for reduced motion | `still.svg#<movement>` in the full-body or head-only GIF directory |
| Standalone full-body sitting pose | `webui/static/myaaw-mascot/<color>/still-sitting.svg` |
| Transparent full-body GIF | `webui/static/myaaw-mascot/<color>/<movement>.gif` |
| Transparent head-only GIF | `webui/static/myaaw-mascot/<color>/head/<movement>.gif` |

The page advertises the 48 px ICO frame as a fallback and declares the scalable SVG last. The ICO also includes 16 px and 32 px frames for clients that request `/favicon.ico` directly. Each maskable PNG has an opaque background and keeps the portrait inside the central safe circle. [HTML icon selection](https://html.spec.whatwg.org/multipage/links.html#rel-icon) · [Manifest icon masks](https://www.w3.org/TR/appmanifest/#icon-masks)

For example, compare the two typing compositions side by side. Both run at 10 frames per second on a 160 × 160 canvas. [Full-body typing](../../webui/static/myaaw-mascot/encre/typing.gif) · [Head-only typing](../../webui/static/myaaw-mascot/encre/head/typing.gif)

## Change a character

Edit the character's one-word name, coat, crown, and shadow colors in the shared palette. Keep the color key stable for existing agents. Run a full export after a name or palette change so the family sheet and character files agree. When adding a selectable color, also update the WebUI color list, localized color label, group accent mapping, and the agent registry's accepted keys. [Palette](../../webui/src/lib/mascot-palette.json) · [WebUI colors](../../webui/src/lib/bloub.ts) · [Group accents](../../webui/src/lib/components/groups/accent.ts) · [Agent registry](../../internal/agentdir/agentdir.go)

## Change a movement

1. Edit an entry in `motions` or add one with its own key. Set `seconds` and define `at(t)` to return the pose for that point in time. Use `loop: true` for continuous activity. A one-shot includes the final pose at `t = 1` and stops there.
2. For a new prop or gesture, edit `drawing` for the full body and `headDrawing` for the close-up. Both use the same `head` function for the face and folded ear. The close-up has its own composition so a thought bubble or laptop remains visible.
3. Export the movement for one color first. Open both GIFs on a light and dark background and inspect the first frame, the most extended pose, and the loop or final hold. Run the full export when the motion is ready, then add both preview links to the design brief.

The renderer and drawing use the same 160-unit coordinate space. Leave clear space inside all four edges throughout the movement. The exporter arranges the poses in a horizontal strip, splits it into frames, and writes transparent GIFs with disposal information for moving ears, paws, and props. [Drawing and motion definitions](artwork.mjs) · [Export script](export.mjs)
