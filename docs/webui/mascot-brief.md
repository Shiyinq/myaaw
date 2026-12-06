# Myaaw Mascot Design Brief

**Myaaw** is the ink-blue cat who keeps your place in the workspace. When an agent needs a decision, Myaaw raises a cream paw, looks at you, and waits. The raised paw comes from the Myaaw logo. The tail has a shallow notch like the end of a ribbon bookmark, a reminder that a paused conversation can be picked up again. [Painted concept](../images/mascot/myaaw.png) · [Myaaw logo](../../webui/src/lib/components/common/Logo.svelte)

Myaaw is patient, curious, and a little mischievous when idle. An ear turns first when a message arrives. At rest, the cat sometimes peeks over a paw. When a run fails, the paws come down and the eyes stay open. The interface gives the error details and available actions.

## The Myaaw Family

![The twelve cats in the Myaaw family, each with a different coat color, a folded ear, and a raised cream paw.](../images/mascot/myaaw-family.png)

Each cat has a one-word name and a distinct coat. The avatar picker pairs that name with the localized color label on hover and for screen readers. The bot list displays the user's agent name. An agent's stored color determines the portrait, and an empty or unknown color selects Myaaw.

| Character | Coat | Painted concept | Profile | Animation collections |
| --- | --- | --- | --- | --- |
| Myaaw | Midnight ink | [PNG](../images/mascot/myaaw.png) | [Portrait](../../webui/static/myaaw-mascot/encre/profile.svg) | [Full body](../../webui/static/myaaw-mascot/encre/) · [Head only](../../webui/static/myaaw-mascot/encre/head/) |
| Brumek | Chestnut | [PNG](../images/mascot/myaaw-brumek.png) | [Portrait](../../webui/static/myaaw-mascot/brun/profile.svg) | [Full body](../../webui/static/myaaw-mascot/brun/) · [Head only](../../webui/static/myaaw-mascot/brun/head/) |
| Ruzai | Brick red | [PNG](../images/mascot/myaaw-ruzai.png) | [Portrait](../../webui/static/myaaw-mascot/rouge/profile.svg) | [Full body](../../webui/static/myaaw-mascot/rouge/) · [Head only](../../webui/static/myaaw-mascot/rouge/head/) |
| Jingko | Persimmon | [PNG](../images/mascot/myaaw-jingko.png) | [Portrait](../../webui/static/myaaw-mascot/orange/profile.svg) | [Full body](../../webui/static/myaaw-mascot/orange/) · [Head only](../../webui/static/myaaw-mascot/orange/head/) |
| Ambril | Amber | [PNG](../images/mascot/myaaw-ambril.png) | [Portrait](../../webui/static/myaaw-mascot/ambre/profile.svg) | [Full body](../../webui/static/myaaw-mascot/ambre/) · [Head only](../../webui/static/myaaw-mascot/ambre/head/) |
| Lumutri | Moss green | [PNG](../images/mascot/myaaw-lumutri.png) | [Portrait](../../webui/static/myaaw-mascot/vert/profile.svg) | [Full body](../../webui/static/myaaw-mascot/vert/) · [Head only](../../webui/static/myaaw-mascot/vert/head/) |
| Toskir | Turquoise | [PNG](../images/mascot/myaaw-toskir.png) | [Portrait](../../webui/static/myaaw-mascot/turquoise/profile.svg) | [Full body](../../webui/static/myaaw-mascot/turquoise/) · [Head only](../../webui/static/myaaw-mascot/turquoise/head/) |
| Nilaru | Indigo blue | [PNG](../images/mascot/myaaw-nilaru.png) | [Portrait](../../webui/static/myaaw-mascot/bleu/profile.svg) | [Full body](../../webui/static/myaaw-mascot/bleu/) · [Head only](../../webui/static/myaaw-mascot/bleu/head/) |
| Ulvio | Violet | [PNG](../images/mascot/myaaw-ulvio.png) | [Portrait](../../webui/static/myaaw-mascot/violet/profile.svg) | [Full body](../../webui/static/myaaw-mascot/violet/) · [Head only](../../webui/static/myaaw-mascot/violet/head/) |
| Rosumi | Dusty rose | [PNG](../images/mascot/myaaw-rosumi.png) | [Portrait](../../webui/static/myaaw-mascot/rose/profile.svg) | [Full body](../../webui/static/myaaw-mascot/rose/) · [Head only](../../webui/static/myaaw-mascot/rose/head/) |
| Kelun | Slate gray | [PNG](../images/mascot/myaaw-kelun.png) | [Portrait](../../webui/static/myaaw-mascot/gris/profile.svg) | [Full body](../../webui/static/myaaw-mascot/gris/) · [Head only](../../webui/static/myaaw-mascot/gris/head/) |
| Kremilu | Wheat cream | [PNG](../images/mascot/myaaw-kremilu.png) | [Portrait](../../webui/static/myaaw-mascot/creme/profile.svg) | [Full body](../../webui/static/myaaw-mascot/creme/) · [Head only](../../webui/static/myaaw-mascot/creme/head/) |

## Drawing the character

| Feature | Direction |
| --- | --- |
| Folded ear | Seen from the front, the ear on the viewer's left folds outward. Draw a single contour from the forehead to its tip. Let the crown color run across the fold, with a small warm triangle showing the underside. The opposite ear stands upright. Keep the fold on the same side when the gaze changes. |
| Eyes | Use gold almond-shaped eyes and elongated dark pupils in the portraits and GIFs. Use the eyelids, brows, and direction of gaze to change the expression. Both framings use the same eye drawing. |
| Cream paw | Raise the paw on the viewer's right to cheek height. Keep a sliver of background between paw and cheek. The palm shows three toes and one central pad in the full-body drawing. |
| Bookmark tail | Curve a thick tail away from the haunch. Flatten its tip and cut one shallow V into the end. In illustrations with a page or panel, the tip can mark the place where the conversation paused. |
| Body and coat | Give the seated cat wide haunches and narrow shoulders. Shift the weight toward the planted foreleg when the other paw rises. Carry the lighter saddle color from the back into the crown. Keep the cream muzzle and toes across every coat color. |

Check the folded ear and the gap beside the raised paw in silhouette. At bot-list size, simplify the whiskers and toe details so the ear and eyes survive. Use the previous Bloub collection to identify interface states. Build Myaaw's contours and gestures from its own character drawing.

## Framing and motion

Every cat has **27 movements in two framings**. Both are transparent 160 × 160 GIFs. The full-body version uses posture, paws, and tail. The head-only version enlarges the face and carries the action through the eyes, ears, and tilt of the head. The static profile has its own composition for 15–34 px bot and group avatars.

| Activity | Full body | Head only |
| --- | --- | --- |
| Typing on a laptop | Two cream paws alternate on the keyboard of an open laptop. | The eyes follow the line above the laptop lid, with small tapping marks at the sides. |
| Thinking | The head tilts, a paw rests under the chin, and three dots pulse inside a thought bubble. | The same bubble sits above the folded ear, clear of both eyes. |
| Crying | The head bobs with each sob and one paw comes up to wipe a cheek. Blue tears collect beneath the eyes and fall on alternating beats. | The mouth turns down, the head trembles, and both tracks of falling tears are visible. |
| Angry | The ears pin back and the tail lashes. The cat bares two small fangs as a red anger mark pulses over the folded ear. | The lowered inner brows, fangs, and pulsing mark carry the expression. |
| Wow | The cat lifts a paw and freezes in wonder. Its eyes open wide, its mouth forms an O, and two gold stars appear. | The same gesture plays through the widening pupils and opening mouth, with the stars held in the final pose. |

| Activity | Full-body preview | Head-only preview |
| --- | --- | --- |
| Typing | ![Myaaw typing on a laptop](../../webui/static/myaaw-mascot/encre/typing.gif) | ![Myaaw's face above the laptop lid](../../webui/static/myaaw-mascot/encre/head/typing.gif) |
| Thinking | ![Myaaw thinking with a paw under the chin](../../webui/static/myaaw-mascot/encre/thinking.gif) | ![Myaaw's face with a three-dot thought bubble](../../webui/static/myaaw-mascot/encre/head/thinking.gif) |
| Cry | ![Myaaw sobbing and wiping a cheek](../../webui/static/myaaw-mascot/encre/cry.gif) | ![Tears falling from Myaaw's eyes](../../webui/static/myaaw-mascot/encre/head/cry.gif) |
| Angry | ![Myaaw lashing its tail and baring its fangs](../../webui/static/myaaw-mascot/encre/angry.gif) | ![Myaaw glaring with a red anger mark](../../webui/static/myaaw-mascot/encre/head/angry.gif) |
| Wow | ![Myaaw raising a paw in wonder](../../webui/static/myaaw-mascot/encre/wow.gif) | ![Myaaw with wide eyes and sparkling stars](../../webui/static/myaaw-mascot/encre/head/wow.gif) |

### Movement library

A one-shot ends on its final pose. A loop continues until the interface changes state. The 16 expression keys and six cycle keys from Bloub sit alongside five new movements.

| Movement | Playback | Myaaw GIFs |
| --- | --- | --- |
| Rest and breathe | Loop | [Full body](../../webui/static/myaaw-mascot/encre/neutre.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/neutre.gif) |
| Blink at rest | Loop | [Full body](../../webui/static/myaaw-mascot/encre/idle.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/idle.gif) |
| Look around | Loop | [Full body](../../webui/static/myaaw-mascot/encre/idle2.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/idle2.gif) |
| Listen to an incoming message | Once | [Full body](../../webui/static/myaaw-mascot/encre/attentif.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/attentif.gif) |
| Tilt toward something interesting | Once | [Full body](../../webui/static/myaaw-mascot/encre/curieux.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/curieux.gif) |
| Think with a three-dot bubble | Loop | [Full body](../../webui/static/myaaw-mascot/encre/thinking.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/thinking.gif) |
| Wait for a process | Loop | [Full body](../../webui/static/myaaw-mascot/encre/loading.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/loading.gif) |
| Tap while using a tool | Loop | [Full body](../../webui/static/myaaw-mascot/encre/excite.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/excite.gif) |
| Type on a laptop | Loop | [Full body](../../webui/static/myaaw-mascot/encre/typing.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/typing.gif) |
| Peek shyly | Loop | [Full body](../../webui/static/myaaw-mascot/encre/timide.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/timide.gif) |
| Pause for approval | Once | [Full body](../../webui/static/myaaw-mascot/encre/surpris.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/surpris.gif) |
| Signal a new result | Once | [Full body](../../webui/static/myaaw-mascot/encre/notification.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/notification.gif) |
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
| Lower the eyelids in boredom | Once | [Full body](../../webui/static/myaaw-mascot/encre/blase.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/blase.gif) |
| Nod off | Loop | [Full body](../../webui/static/myaaw-mascot/encre/somnolent.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/somnolent.gif) |
| Sleep | Loop | [Full body](../../webui/static/myaaw-mascot/encre/sleep.gif) · [Head only](../../webui/static/myaaw-mascot/encre/head/sleep.gif) |

## Use in the interface

- **Bot list and avatar picker.** Use the static SVG portrait for individual bots, compact rows, and group members. Leave the corners of the avatar tile available for the runtime badge and status dot.
- **Chat states.** Use a listening pose while waiting for a reply, the bubble during reasoning, and the laptop while composing an answer. For approval, play the raised-paw gesture once and hold. Position it beside the request and direct the cat's gaze toward the user so both decision buttons receive equal weight.
- **Small and large placements.** Use the head composition when space is tight, and the full body when the paws or tail help explain the action. Compare the darkest and lightest coats on both light and dark backgrounds. Keep a consistent visual baseline when switching states.
- **Accessibility.** Use a still image when reduced motion is enabled. Mark the mascot as decorative next to a status or agent name. When it represents a status alone, give that status an accessible name. The offline screen can use a sleeping still.

The landing page header and footer use Myaaw’s ink-blue portrait. The browser tab and installed app icons place the same face on a cream tile to keep the ears and eyes visible on light and dark backgrounds.

The sidebar, Bots Lounge, Cockpit, agent panels, and group rosters use the selected coat in a head portrait or head animation. The splash and empty states use full-body GIFs. Chat shows the thought bubble while reasoning and the laptop while writing. Reduced motion selects a still of the same movement and framing, using either the dashboard preference or the operating system setting. The root README uses the original painted concept. [Asset selection](../../webui/src/lib/bloub.ts) · [Display component](../../webui/src/lib/components/common/Bloub.svelte) · [Project README](../../README.md)

## Ideas for future movements

These are proposals for the next drawing session.

| Moment | Full body | Head only |
| --- | --- | --- |
| Reviewing a diff | Myaaw pins two overlapping sheets with a paw, then moves one whisker down the changed lines. | The gaze moves between two page edges. A plus and a minus mark the lines. |
| Running tests | Three small test tiles turn over one at a time. Myaaw taps the last tile with a paw when it shows a check. | Three dots settle into checks beneath the muzzle. Save the final check for a successful run. |
| Debugging | Myaaw leans over a magnifying glass and follows a crooked line to a missing bracket. | One gold eye enlarges through the lens as the bracket comes into focus. |
| Taking a stretch break | The front paws reach forward while the bookmark tail lifts and uncurls. | The eyes close and the muzzle opens in a slow yawn. |
| Keeping a reading place | Myaaw turns a page, tucks the tail tip between the sheets, and looks up. | The eyes follow a line, then peek above the book when the page turns. |
| Listening at the window | Rain beads slide down the glass. The upright ear follows a drop while the folded ear rests. | A single drop crosses the corner and the eyes track it. |

## Source artwork and export

The original painting and its color editions were made with ImageGen. For each edition, use the original transparent PNG as the reference and change the coat, crown, and shadow to the character's palette. Preserve the pose, golden eyes, cream markings, folded ear, tail notch, and paper texture. The family table links each full-resolution painting.

The editable vector artwork drives the portraits, both GIF framings, and the family sheet. See the script README for prerequisites, export commands, and instructions for adding colors or movements. [Exporter README](../../scripts/mascot/README.md) · [Drawing and motion source](../../scripts/mascot/artwork.mjs) · [Names and palette](../../webui/src/lib/mascot-palette.json)

<details>
<summary>ImageGen prompt for the painted concept</summary>

Use case: stylized-concept. Create the definitive first character illustration for Myaaw, the resident cat of a personal AI workspace. Square, full-body, one cat only, all edges and tail visible with a little breathing room, isolated on transparent background; no lettering, frames, shadows outside the character, stickers or props. Shape language of an editorial children's-book spot illustration drawn with cut paper, flat screenprinted gouache and an economical brush pen. Lovably eccentric, quietly attentive, a little sly. A seated pear-shaped real feline body on strong haunches, narrow sloping shoulders, broad angular cheeks, small olive-gold almond eyes under a heavy brow, short ivory muzzle and whiskers. Ink-blue coat, a slightly lighter midnight-indigo saddle flowing up the back into the crown, warm ivory toes. Strong intentional asymmetric silhouette: the ear on the VIEWER'S LEFT is folded outward and nearly horizontal like a turned-down corner of a page, and the ear on the VIEWER'S RIGHT is upright and pointed. The ivory front paw on the VIEWER'S RIGHT is lifted beside its cheek, with a clean sliver of background between it and the face, three toes and a single charcoal central pad seen palm-out. Other paw rests on ground. Single thick tail visibly grows from the left hip and curls to the VIEWER'S LEFT, flattening into a broad paper-bookmark-shaped tip with ONE shallow V-shaped fishtail cut into its END; keep the curl and the actual notched tip exposed and recognizable even at small size. Deliberate ink shapes, slightly imperfect craft edges, warm expressive eyes. Avoid glossy anime, spherical blob silhouettes, gradients, robot, collar, gadgets, bell, emblems, lettering. This is a carefully designed character, the gesture should look like 'your turn, I'm listening'.

</details>
