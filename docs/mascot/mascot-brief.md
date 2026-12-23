# Myaaw Mascot Design Brief

**Myaaw** is the ink-blue cat who keeps your place in the workspace. When an agent needs a decision, Myaaw raises a cream paw, looks at you, and waits. The raised paw comes from the Myaaw logo. The tail has a shallow notch like the end of a ribbon bookmark, a reminder that a paused conversation can be picked up again. [Painted concept](image/myaaw.png) · [Myaaw logo](../../webui/src/lib/components/common/Logo.svelte)

Myaaw is patient, curious, and a little mischievous when idle. An ear turns first when a message arrives. At rest, the cat sometimes peeks over a paw. When a run fails, the paws come down and the eyes stay open. The interface gives the error details and available actions.

The Myaaw name and all twelve character designs, including the paintings, portraits, icons, and animated GIFs, are excluded from the software’s MIT license. The [name and mascot policy](brand-policy.md) explains how you can use the artwork. The [mascot history](history.md) traces the raised-paw logo, the Bloub animations, and the twelve cats used today. For direct public GitHub URLs to all 49 painted PNG files (painted concepts, circular-crop profiles, and sitting paintings), see the [mascot image catalog](image.md).

## The Myaaw Family

![The twelve cats in the Myaaw family, each with a different coat color, a folded ear, and a raised cream paw.](image/myaaw-family.png)

Each cat has a one-word name and a distinct coat. The avatar picker pairs that name with the localized color label on hover and for screen readers. The bot list displays the user's agent name. An agent's stored color determines the portrait, and an empty or unknown color selects Myaaw.

| Character | Coat | Painted concept | Profile | Animation collections |
| --- | --- | --- | --- | --- |
| Myaaw | Midnight ink | [PNG](image/myaaw.png) | [Portrait](../../webui/static/myaaw-mascot/encre/profile.svg) | [Full body](../../webui/static/myaaw-mascot/encre/) · [Head only](../../webui/static/myaaw-mascot/encre/head/) |
| Brumek | Chestnut | [PNG](image/myaaw-brumek.png) | [Portrait](../../webui/static/myaaw-mascot/brun/profile.svg) | [Full body](../../webui/static/myaaw-mascot/brun/) · [Head only](../../webui/static/myaaw-mascot/brun/head/) |
| Ruzai | Brick red | [PNG](image/myaaw-ruzai.png) | [Portrait](../../webui/static/myaaw-mascot/rouge/profile.svg) | [Full body](../../webui/static/myaaw-mascot/rouge/) · [Head only](../../webui/static/myaaw-mascot/rouge/head/) |
| Jingko | Persimmon | [PNG](image/myaaw-jingko.png) | [Portrait](../../webui/static/myaaw-mascot/orange/profile.svg) | [Full body](../../webui/static/myaaw-mascot/orange/) · [Head only](../../webui/static/myaaw-mascot/orange/head/) |
| Ambril | Amber | [PNG](image/myaaw-ambril.png) | [Portrait](../../webui/static/myaaw-mascot/ambre/profile.svg) | [Full body](../../webui/static/myaaw-mascot/ambre/) · [Head only](../../webui/static/myaaw-mascot/ambre/head/) |
| Lumutri | Moss green | [PNG](image/myaaw-lumutri.png) | [Portrait](../../webui/static/myaaw-mascot/vert/profile.svg) | [Full body](../../webui/static/myaaw-mascot/vert/) · [Head only](../../webui/static/myaaw-mascot/vert/head/) |
| Toskir | Turquoise | [PNG](image/myaaw-toskir.png) | [Portrait](../../webui/static/myaaw-mascot/turquoise/profile.svg) | [Full body](../../webui/static/myaaw-mascot/turquoise/) · [Head only](../../webui/static/myaaw-mascot/turquoise/head/) |
| Nilaru | Indigo blue | [PNG](image/myaaw-nilaru.png) | [Portrait](../../webui/static/myaaw-mascot/bleu/profile.svg) | [Full body](../../webui/static/myaaw-mascot/bleu/) · [Head only](../../webui/static/myaaw-mascot/bleu/head/) |
| Ulvio | Violet | [PNG](image/myaaw-ulvio.png) | [Portrait](../../webui/static/myaaw-mascot/violet/profile.svg) | [Full body](../../webui/static/myaaw-mascot/violet/) · [Head only](../../webui/static/myaaw-mascot/violet/head/) |
| Rosumi | Dusty rose | [PNG](image/myaaw-rosumi.png) | [Portrait](../../webui/static/myaaw-mascot/rose/profile.svg) | [Full body](../../webui/static/myaaw-mascot/rose/) · [Head only](../../webui/static/myaaw-mascot/rose/head/) |
| Kelun | Slate gray | [PNG](image/myaaw-kelun.png) | [Portrait](../../webui/static/myaaw-mascot/gris/profile.svg) | [Full body](../../webui/static/myaaw-mascot/gris/) · [Head only](../../webui/static/myaaw-mascot/gris/head/) |
| Kremilu | Wheat cream | [PNG](image/myaaw-kremilu.png) | [Portrait](../../webui/static/myaaw-mascot/creme/profile.svg) | [Full body](../../webui/static/myaaw-mascot/creme/) · [Head only](../../webui/static/myaaw-mascot/creme/head/) |

## Drawing the character

| Feature | Direction |
| --- | --- |
| Folded ear | Seen from the front, the ear on the viewer's left folds outward. Draw a single contour from the forehead to its tip. Let the crown color run across the fold, with a small warm triangle showing the underside. The opposite ear stands upright. Keep the fold on the same side when the gaze changes. |
| Eyes | Use gold almond-shaped eyes and elongated dark pupils in the portraits and GIFs. Use the eyelids, brows, and direction of gaze to change the expression. Both framings use the same eye drawing. |
| Cream paw | Raise the paw on the viewer's right to cheek height. Keep a sliver of background between paw and cheek. The open palm shows three toes and one warm brown pad in both the full-body drawing and the SVG profile. |
| Bookmark tail | Curve a thick tail away from the haunch. Flatten its tip and cut one shallow V into the end. In illustrations with a page or panel, the tip can mark the place where the conversation paused. |
| Body and coat | Give the seated cat wide haunches and narrow shoulders. Shift the weight toward the planted foreleg when the other paw rises. Carry the lighter saddle color from the back into the crown. Keep the cream muzzle and toes across every coat color. |

Check the folded ear and the gap beside the raised paw in silhouette. At bot-list size, simplify the whiskers and toe details so the ear and eyes survive. Use the [movement library](#movement-library) to choose a gesture for each interface state.

## Framing and motion

Every cat has **38 movements in two framings**. Both are transparent 160 × 160 GIFs. The full-body version uses posture, paws, and tail. The head-only version enlarges the face and carries the action through the eyes, ears, and tilt of the head. The static profile has its own composition for 15–34 px bot and group avatars.

| Activity | Full body | Head only |
| --- | --- | --- |
| Typing on a laptop | The laptop sits level in front of the cat. Two cream paws alternate on the keys just above the lid. | The eyes follow the line above the laptop lid, with small tapping marks at the sides. |
| Thinking | A bent foreleg brings a curled cream paw under the tilted chin. Three dots pulse in a thought bubble. | The same bubble sits above the folded ear, clear of both eyes. |
| Sleeping | The cat curls up under three drifting Zs. | Three Zs float above the folded ear and both eyes stay closed. |
| Notification | A gold bell swings as the paw rises. | The bell rings beside the face and stays visible in the final frame. |
| Crying | The head bobs with each sob and one paw comes up to wipe a cheek. Blue tears collect beneath the eyes and fall on alternating beats. | The mouth turns down, the head trembles, and both tracks of falling tears are visible. |
| Angry | The ears pin back and the tail lashes. The cat bares two small fangs as a red anger mark pulses over the folded ear. | The lowered inner brows, fangs, and pulsing mark carry the expression. |
| Wow | The cat lifts a paw and freezes in wonder. Its eyes open wide, its mouth forms an O, and two gold stars appear. | The same gesture plays through the widening pupils and opening mouth, with the stars held in the final pose. |
| Falling in love | Both forelegs curl across the chest. Each cream paw rests near the opposite shoulder, and the two elbows draw in for a gentle squeeze. Three rose-colored hearts float past the folded ear. | The cheeks blush, the gold eyes soften, and the hearts rise beside the face. |

| Activity | Full-body preview | Head-only preview |
| --- | --- | --- |
| Typing | ![Myaaw typing on a laptop](../../webui/static/myaaw-mascot/encre/typing.gif) | ![Myaaw's face above the laptop lid](../../webui/static/myaaw-mascot/encre/head/typing.gif) |
| Thinking | ![Myaaw thinking with a paw under the chin](../../webui/static/myaaw-mascot/encre/thinking.gif) | ![Myaaw's face with a three-dot thought bubble](../../webui/static/myaaw-mascot/encre/head/thinking.gif) |
| Cry | ![Myaaw sobbing and wiping a cheek](../../webui/static/myaaw-mascot/encre/cry.gif) | ![Tears falling from Myaaw's eyes](../../webui/static/myaaw-mascot/encre/head/cry.gif) |
| Angry | ![Myaaw lashing its tail and baring its fangs](../../webui/static/myaaw-mascot/encre/angry.gif) | ![Myaaw glaring with a red anger mark](../../webui/static/myaaw-mascot/encre/head/angry.gif) |
| Wow | ![Myaaw raising a paw in wonder](../../webui/static/myaaw-mascot/encre/wow.gif) | ![Myaaw with wide eyes and sparkling stars](../../webui/static/myaaw-mascot/encre/head/wow.gif) |
| Love | ![Myaaw hugging its chest beneath floating hearts](../../webui/static/myaaw-mascot/encre/love.gif) | ![Blushing Myaaw with floating hearts](../../webui/static/myaaw-mascot/encre/head/love.gif) |

### Movement library

A one-shot ends on its final pose. A loop continues until the interface changes state. All twelve coat colors share the same movement keys and playback timing.

| Movement | Playback | Myaaw GIFs |
| --- | --- | --- |
| Rest and breathe | Loop | [Full body](../../webui/static/myaaw-mascot/encre/neutre.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/neutre.gif) |
| Sit with both front paws planted | Loop | [Full body](../../webui/static/myaaw-mascot/encre/sitting.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/sitting.gif) · [Full-body still](../../webui/static/myaaw-mascot/encre/still-sitting.svg) |
| Blink at rest with a paw beside the cheek | Loop | [Full body](../../webui/static/myaaw-mascot/encre/idle.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/idle.gif) |
| Look around while holding the same raised-paw pose | Loop | [Full body](../../webui/static/myaaw-mascot/encre/idle2.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/idle2.gif) |
| Listen to an incoming message | Once | [Full body](../../webui/static/myaaw-mascot/encre/attentif.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/attentif.gif) |
| Tilt toward something interesting | Once | [Full body](../../webui/static/myaaw-mascot/encre/curieux.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/curieux.gif) |
| Think with a three-dot bubble | Loop | [Full body](../../webui/static/myaaw-mascot/encre/thinking.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/thinking.gif) |
| Wait for a process | Loop | [Full body](../../webui/static/myaaw-mascot/encre/loading.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/loading.gif) |
| Tap while using a tool | Loop | [Full body](../../webui/static/myaaw-mascot/encre/excite.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/excite.gif) |
| Type on a laptop | Loop | [Full body](../../webui/static/myaaw-mascot/encre/typing.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/typing.gif) |
| Peek shyly | Loop | [Full body](../../webui/static/myaaw-mascot/encre/timide.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/timide.gif) |
| Pause for approval | Once | [Full body](../../webui/static/myaaw-mascot/encre/surpris.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/surpris.gif) |
| Signal a new result with a ringing bell | Once | [Full body](../../webui/static/myaaw-mascot/encre/notification.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/notification.gif) |
| Blink with satisfaction | Once | [Full body](../../webui/static/myaaw-mascot/encre/heureux.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/heureux.gif) |
| Wink one eye | Once | [Full body](../../webui/static/myaaw-mascot/encre/wink.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/wink.gif) |
| Lift the chin with pride | Once | [Full body](../../webui/static/myaaw-mascot/encre/fier.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/fier.gif) |
| Laugh | Loop | [Full body](../../webui/static/myaaw-mascot/encre/hilare.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/hilare.gif) |
| Lower the head after a setback | Once | [Full body](../../webui/static/myaaw-mascot/encre/triste.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/triste.gif) |
| Tilt the head in confusion | Once | [Full body](../../webui/static/myaaw-mascot/encre/confus.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/confus.gif) |
| Give a cautious side glance | Once | [Full body](../../webui/static/myaaw-mascot/encre/mefiant.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/mefiant.gif) |
| Recoil briefly | Once | [Full body](../../webui/static/myaaw-mascot/encre/effraye.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/effraye.gif) |
| Furrow the brows | Once | [Full body](../../webui/static/myaaw-mascot/encre/colere.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/colere.gif) |
| Cry with falling tears | Loop | [Full body](../../webui/static/myaaw-mascot/encre/cry.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/cry.gif) |
| Glare and bare the fangs | Loop | [Full body](../../webui/static/myaaw-mascot/encre/angry.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/angry.gif) |
| Marvel with sparkling stars | Once | [Full body](../../webui/static/myaaw-mascot/encre/wow.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/wow.gif) |
| Fall in love with floating hearts | Loop | [Full body](../../webui/static/myaaw-mascot/encre/love.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/love.gif) |
| Lower the eyelids in boredom | Once | [Full body](../../webui/static/myaaw-mascot/encre/blase.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/blase.gif) |
| Nod off | Loop | [Full body](../../webui/static/myaaw-mascot/encre/somnolent.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/somnolent.gif) |
| Sleep with three drifting Zs | Loop | [Full body](../../webui/static/myaaw-mascot/encre/sleep.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/sleep.gif) |

### Coding and everyday movements

The examples show Myaaw in midnight ink. Each movement also has a reduced-motion still in both framings. Use the final check in `run-tests` to illustrate a successful run.

| Movement | Key and playback | Full body | Head only |
| --- | --- | --- | --- |
| Review a diff | `review-diff` · Loop | A cream paw pins overlapping sheets. The eyes and a margin pointer track the red deletion and green addition. [GIF](../../webui/static/myaaw-mascot/encre/review-diff.gif) | The head moves between the minus and plus marks on the page edges. [GIF](../../webui/static/myaaw-mascot/encre/head/review-diff.gif) |
| Run tests | `run-tests` · Once | Three tiles flip from dots to checks in order as the paw reaches the last tile. [GIF](../../webui/static/myaaw-mascot/encre/run-tests.gif) | A row of three checks settles beneath the muzzle. The last frame holds the successful result. [GIF](../../webui/static/myaaw-mascot/encre/head/run-tests.gif) |
| Find a missing bracket | `debug` · Once | Myaaw leans over a code card and follows the line to the closing bracket. [GIF](../../webui/static/myaaw-mascot/encre/debug.gif) | A magnifying glass moves over one gold eye and enlarges it as the bracket comes into focus. [GIF](../../webui/static/myaaw-mascot/encre/head/debug.gif) |
| Take a stretch break | `stretch` · Loop | The haunches rise and the notched tail lifts as both forepaws reach forward. [GIF](../../webui/static/myaaw-mascot/encre/stretch.gif) | The eyes squeeze shut and the muzzle opens in a slow yawn. [GIF](../../webui/static/myaaw-mascot/encre/head/stretch.gif) |
| Mark a place in a book | `read` · Loop | Myaaw follows the page turn and slides the notched end of its tail over the book’s spine. [GIF](../../webui/static/myaaw-mascot/encre/read.gif) | The eyes scan the open book and peek up as a page turns. [GIF](../../webui/static/myaaw-mascot/encre/head/read.gif) |
| Watch the rain | `rain` · Loop | A blue-gray cloud releases slanted rain into a puddle. Myaaw follows the drops as ripples spread beside its paws. [GIF](../../webui/static/myaaw-mascot/encre/rain.gif) | A cloud and two staggered rows of blue rain streaks are visible above the folded ear from the first frame. The eyes and upright ear follow the shower. [GIF](../../webui/static/myaaw-mascot/encre/head/rain.gif) |

### Everyday play and grooming

| Movement | Full body | Head only |
| --- | --- | --- |
| Catch a firefly · `firefly` | A winged firefly descends into Myaaw’s open paws. The paws cup its glow for a beat, then part as it flies up again. [GIF](../../webui/static/myaaw-mascot/encre/firefly.gif) | The firefly hovers near the nose and drifts away. The pupils follow it, catching a gold glint. [GIF](../../webui/static/myaaw-mascot/encre/head/firefly.gif) |
| Wash the face · `wash-face` | Myaaw licks a cream paw and sweeps it up the cheek. One eye closes as the paw passes. [GIF](../../webui/static/myaaw-mascot/encre/wash-face.gif) | The tongue, paw, and closing eyelid show the lick and wipe in close-up. [GIF](../../webui/static/myaaw-mascot/encre/head/wash-face.gif) |
| Bat a ball of yarn · `yarn` | A paw taps a coral ball. Its wrapped strands rotate and a loose end trails across the floor as it rolls back. [GIF](../../webui/static/myaaw-mascot/encre/yarn.gif) | The eyes follow the winding strands as the ball rolls below the whiskers. [GIF](../../webui/static/myaaw-mascot/encre/head/yarn.gif) |

All three activities loop. Their reduced-motion stills retain the firefly, raised washing paw, or yarn ball in both framings.

## Use in the interface

- **Bot list and avatar picker.** Use the static SVG portrait for individual bots, compact rows, and group members. Leave the corners of the avatar tile available for the runtime badge and status dot.
- **Chat states.** Use a listening pose while waiting for a reply, the bubble during reasoning, and the laptop while composing an answer. For approval, play the raised-paw gesture once and hold. Position it beside the request and direct the cat's gaze toward the user so both decision buttons receive equal weight.
- **Small and large placements.** Use the head composition when space is tight, and the full body when the paws or tail help explain the action. Compare the darkest and lightest coats on both light and dark backgrounds. Keep a consistent visual baseline when switching states.
- **Accessibility.** Use a still image when reduced motion is enabled. Mark the mascot as decorative next to a status or agent name. When it represents a status alone, give that status an accessible name. The offline screen can use a sleeping still.

The landing page header and footer show the cat from the selected family theme. Other themes use Myaaw’s ink-blue portrait. The browser tab and installed app icons show Myaaw on a cream tile to keep the ears and eyes visible on light and dark backgrounds.

The sidebar, Bots Lounge, Cockpit, agent panels, and group rosters use the selected coat in a head portrait or head animation. The splash and empty states use full-body GIFs. Chat shows the thought bubble while reasoning and the laptop while writing. Reduced motion selects a still of the same movement and framing, using either the dashboard preference or the operating system setting. The root README uses the original painted concept. [Asset selection](../../webui/src/lib/bloub.ts) · [Display component](../../webui/src/lib/components/common/Bloub.svelte) · [Project README](../../README.md)

## Generate the mascot assets

Edit `motions` in `scripts/mascot/artwork.mjs` to change the timing or poses. The `drawing` function renders the full body and `headDrawing` renders the close-up. Both use the same face and coat palette. [Drawing and motion source](../../scripts/mascot/artwork.mjs) · [Character names and colors](../../webui/src/lib/mascot-palette.json)

Run the exporter from the repository root with Node.js 22.12 or later and ImageMagick 7 (`magick` on your path). To preview a change, pass the stored color key followed by the movement key. For example, `encre firefly` exports Myaaw catching a firefly in both framings and refreshes the ink-blue portrait and reduced-motion sheets.

```sh
# Preview one movement for one cat
node scripts/mascot/export.mjs encre firefly

# Regenerate all colors, movements, portraits, the family sheet, and brand icons
node scripts/mascot/export.mjs

# Regenerate only the browser and app icons
node scripts/mascot/export.mjs --brand
```

Open the two GIFs side by side to check the gesture. Full-body GIFs go in `webui/static/myaaw-mascot/<color>/` and close-ups go in its `head/` directory. The exporter replaces the selected files. [Full-body firefly](../../webui/static/myaaw-mascot/encre/firefly.gif) · [Head-only firefly](../../webui/static/myaaw-mascot/encre/head/firefly.gif) · [Export script](../../scripts/mascot/export.mjs) · [Exporter README](../../scripts/mascot/README.md)

## Source artwork and export

> Myaaw is my project’s mascot. The original PNG illustration and its color variants were generated with OpenAI ImageGen under my art direction.

Each cat has two painted profile pictures cropped from the original illustrations. The square, transparent 512 × 512 portraits leave room for a circular crop around the ears, whiskers, and raised paw. Both poses share one folder. The seated portrait uses the base filename, such as `myaaw-nilaru.png`, and the waving portrait adds `-waved`, as in `myaaw-nilaru-waved.png`. Run `node scripts/mascot/export.mjs --profiles` to rebuild the collection. [Profile pictures](image/profile/)

For each color edition, use the original transparent PNG as the reference and change the coat, crown, and shadow to the character's palette. Preserve the pose, golden eyes, cream markings, folded ear, tail notch, and paper texture. The family table links the raised-paw paintings. Each cat also has a seated painting with both forepaws resting together, saved under the same filename in the sitting collection. [Sitting paintings](image/sitting/)

<details>
<summary>ImageGen prompt for the painted concept</summary>

Use case: stylized-concept. Create the definitive first character illustration for Myaaw, the resident cat of a personal AI workspace. Square, full-body, one cat only, all edges and tail visible with a little breathing room, isolated on transparent background; no lettering, frames, shadows outside the character, stickers or props. Shape language of an editorial children's-book spot illustration drawn with cut paper, flat screenprinted gouache and an economical brush pen. Lovably eccentric, quietly attentive, a little sly. A seated pear-shaped real feline body on strong haunches, narrow sloping shoulders, broad angular cheeks, small olive-gold almond eyes under a heavy brow, short ivory muzzle and whiskers. Ink-blue coat, a slightly lighter midnight-indigo saddle flowing up the back into the crown, warm ivory toes. Strong intentional asymmetric silhouette: the ear on the VIEWER'S LEFT is folded outward and nearly horizontal like a turned-down corner of a page, and the ear on the VIEWER'S RIGHT is upright and pointed. The ivory front paw on the VIEWER'S RIGHT is lifted beside its cheek, with a clean sliver of background between it and the face, three toes and a single charcoal central pad seen palm-out. Other paw rests on ground. Single thick tail visibly grows from the left hip and curls to the VIEWER'S LEFT, flattening into a broad paper-bookmark-shaped tip with ONE shallow V-shaped fishtail cut into its END; keep the curl and the actual notched tip exposed and recognizable even at small size. Deliberate ink shapes, slightly imperfect craft edges, warm expressive eyes. Avoid glossy anime, spherical blob silhouettes, gradients, robot, collar, gadgets, bell, emblems, lettering. This is a carefully designed character, the gesture should look like 'your turn, I'm listening'.

</details>
