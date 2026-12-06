// The UI drawing uses the same pose and asymmetric face as the painted concept.
// All coordinates are in a 160-unit square. The paws stay on the same baseline.
import palette from '../../webui/src/lib/mascot-palette.json' with { type: 'json' };
export const cats = Object.entries(palette).map(([key, { name, coat, crown, shadow }]) => [
	key,
	name,
	coat,
	crown,
	shadow
]);

const ink = '#242030';
const ivory = '#fff0cd';
const ear = '#e4a28b';
const iris = '#ebc25c';
const nose = '#b5766d';
const base = {
	head: 0,
	chin: 0,
	ear: 0,
	tail: 0,
	eye: 1,
	wink: 1,
	gaze: 0,
	brow: 0,
	pawX: 124,
	pawY: 68,
	palm: 0,
	breath: 0
};
const wave = (t) => Math.sin(2 * Math.PI * t);
const ripple = (t) => (1 - Math.cos(2 * Math.PI * t)) / 2;
const ease = (t) => t * t * (3 - 2 * t);
const blink = (t) => 1 - 0.97 * Math.max(0, 1 - Math.abs(t - 0.66) * 5);

// A one-shot finishes on its last frame. A loop returns smoothly to frame zero.
export const motions = {
	idle: {
		loop: true,
		seconds: 3,
		at: (t) => ({ breath: ripple(t), eye: blink(t), pawX: 105, pawY: 102 })
	},
	idle2: {
		loop: true,
		seconds: 3,
		at: (t) => ({
			ear: 9 * ripple(t),
			gaze: 1.4 * wave(t),
			head: 3 * wave(t),
			tail: 3 * wave(t),
			pawX: 105,
			pawY: 102
		})
	},
	loading: {
		loop: true,
		seconds: 2,
		at: (t) => ({ head: -7, eye: 0.8, gaze: 2 * wave(t), tail: 7 * wave(t), pawX: 101, pawY: 103 })
	},
	thinking: {
		loop: true,
		seconds: 2.4,
		at: (t) => ({
			thought: t,
			head: -7 + 2 * wave(t),
			gaze: -1.5 + 0.5 * wave(t),
			eye: 0.85,
			tail: 5 * wave(t),
			pawX: 99,
			pawY: 77,
			palm: -20
		})
	},
	typing: {
		loop: true,
		seconds: 1.6,
		at: (t) => ({
			keys: t,
			head: 5 + 1.5 * wave(2 * t),
			chin: 2 * ripple(2 * t),
			gaze: 1.4 + 1.1 * wave(t),
			ear: 3 * wave(t)
		})
	},
	notification: {
		seconds: 1,
		at: (t) => ({
			head: -5 * ripple(t),
			ear: -11 * ripple(t),
			pawY: 83 - 18 * ease(t),
			palm: 12 * wave(t)
		})
	},
	sleep: {
		loop: true,
		seconds: 3,
		at: (t) => ({ asleep: true, breath: 1.8 * ripple(t), ear: 4 * ripple(t) })
	},
	wink: {
		seconds: 1,
		at: (t) => ({ wink: 1 - 0.99 * ripple(t), head: 4 * ripple(t), palm: -6 * ripple(t) })
	},
	attentif: {
		seconds: 1,
		at: (t) => ({
			ear: -15 * ease(t),
			head: 4 * ease(t),
			gaze: 1.2 * ease(t),
			pawX: 107,
			pawY: 100
		})
	},
	blase: {
		seconds: 1,
		at: (t) => ({
			eye: 1 - 0.7 * ease(t),
			gaze: -2 * ease(t),
			chin: 2 * ease(t),
			pawX: 104,
			pawY: 103
		})
	},
	colere: {
		seconds: 1,
		at: (t) => ({ brow: 4 * ease(t), ear: 14 * ease(t), tail: -9 * ripple(t), pawX: 106, pawY: 99 })
	},
	confus: {
		seconds: 1,
		at: (t) => ({
			head: -13 * ease(t),
			brow: -2 * ease(t),
			gaze: 1.4 * ease(t),
			palm: -13 * ease(t)
		})
	},
	curieux: {
		seconds: 1,
		at: (t) => ({
			head: -9 * ease(t),
			gaze: -1.8 * ease(t),
			tail: 11 * ease(t),
			pawX: 105,
			pawY: 98
		})
	},
	effraye: {
		seconds: 1,
		at: (t) => ({
			eye: 1 + 0.35 * ripple(t),
			chin: 5 * ripple(t),
			ear: 21 * ripple(t),
			pawX: 116,
			pawY: 88 - 10 * ripple(t)
		})
	},
	excite: {
		loop: true,
		seconds: 1.4,
		at: (t) => ({
			head: 4 + 2 * wave(t),
			pawX: 119,
			pawY: 105 + 8 * wave(t),
			palm: 15,
			tail: -4 * wave(t)
		})
	},
	fier: {
		seconds: 1,
		at: (t) => ({
			chin: -4 * ease(t),
			eye: 1 - 0.45 * ease(t),
			palm: -12 * ease(t),
			tail: 6 * ease(t)
		})
	},
	heureux: {
		seconds: 1,
		at: (t) => ({ eye: 1 - 0.97 * ripple(t), tail: 9 * ripple(t), pawX: 104, pawY: 100 })
	},
	hilare: {
		loop: true,
		seconds: 1.4,
		at: (t) => ({
			eye: 0.08,
			head: 4 * wave(t),
			chin: -3 * ripple(2 * t),
			mouth: true,
			palm: -5 * wave(t)
		})
	},
	mefiant: {
		seconds: 1,
		at: (t) => ({
			eye: 1 - 0.6 * ease(t),
			head: 7 * ease(t),
			gaze: -2 * ease(t),
			pawX: 110,
			pawY: 94
		})
	},
	neutre: {
		loop: true,
		seconds: 3.6,
		at: (t) => ({ breath: 1.8 * ripple(t), pawX: 103, pawY: 103 })
	},
	somnolent: {
		loop: true,
		seconds: 3,
		at: (t) => ({
			eye: 0.38 - 0.33 * ripple(t),
			head: -5 * ripple(t),
			chin: 4 * ripple(t),
			pawX: 104,
			pawY: 104
		})
	},
	surpris: {
		seconds: 1.2,
		at: (t) => ({
			eye: 1 + 0.18 * ease(t),
			pawX: 108 + 18 * ease(t),
			pawY: 102 - 38 * ease(t),
			tail: 5 * ease(t)
		})
	},
	timide: {
		loop: true,
		seconds: 2.4,
		at: (t) => ({ head: 4, gaze: 2.3 * wave(t), pawX: 114, pawY: 71 - 4 * ripple(t), palm: -18 })
	},
	cry: {
		loop: true,
		seconds: 2,
		at: (t) => ({
			tears: t,
			eye: 0.45 - 0.27 * ripple(2 * t),
			brow: -4.5,
			head: -4 + 2 * wave(2 * t),
			chin: 3 + 3 * ripple(2 * t),
			pawX: 121 - 5 * ripple(t),
			pawY: 75 - 12 * ripple(t),
			palm: -24
		})
	},
	angry: {
		loop: true,
		seconds: 1.6,
		at: (t) => ({
			fury: ripple(2 * t),
			eye: 0.66,
			brow: 6.4,
			ear: 22 + 5 * ripple(t),
			head: 1.7 * wave(2 * t),
			chin: 2,
			tail: 7 * wave(t),
			pawX: 108,
			pawY: 103
		})
	},
	wow: {
		seconds: 1.5,
		at: (t) => ({
			awe: ease(Math.min(1, 2 * t)),
			sparkle: ripple(1.25 * t),
			eye: 1 + 0.65 * ease(t),
			brow: -2.5 * ease(t),
			head: -3 * ease(t),
			chin: -1.5 * ease(t),
			ear: -4 * ease(t),
			tail: 8 * ease(t),
			pawX: 108 + 8 * ease(t),
			pawY: 99 - 22 * ease(t)
		})
	},
	triste: {
		seconds: 1.2,
		at: (t) => ({
			chin: 4 * ease(t),
			head: -4 * ease(t),
			brow: -3 * ease(t),
			pawX: 114 - 10 * ease(t),
			pawY: 87 + 28 * ease(t)
		})
	}
};

const path = (d, fill, extra = '') => `<path d="${d}" fill="${fill}" ${extra}/>`;
const contour = 'stroke="#272337" stroke-width="1.8" stroke-linejoin="round"';
const line = (d, color = ink, width = 1.7) =>
	path(
		d,
		'none',
		`stroke="${color}" stroke-width="${width}" stroke-linecap="round" stroke-linejoin="round"`
	);
const group = (transform, parts) => `<g transform="${transform}">${parts}</g>`;

function eye(x, y, tilt, open, p) {
	const irisDrawing =
		open < 0.16
			? line('M-7 0 Q-1 -4 7 0', ink, 2.3)
			: group(
					`scale(1 ${open})`,
					path('M-8 -2 Q-3 -5 7 -2 Q4 5 -1 5 Q-5 4 -8 -2Z', iris, contour) +
						`<ellipse cx="${p.gaze}" cy="0.4" rx="${1.8 + 1.5 * (p.awe ?? 0)}" ry="3.6" fill="${ink}"/>`
				);
	return group(`translate(${x} ${y}) rotate(${tilt})`, irisDrawing);
}

function expression(p, small) {
	if (p.tears !== undefined) {
		const drop = (x, y, t) =>
			group(
				`translate(${x} ${y + 20 * t * t}) scale(${0.18 + 0.95 * Math.sin(Math.PI * t)})`,
				path(
					'M0 -5 Q1 -2 3 0 Q5 5 1 6 Q-4 7 -4 2 Q-3 -1 0 -5Z',
					'#79d9f2',
					'stroke="#336684" stroke-width="1"'
				) + line('M-1 1 l-0.6 2', '#f3fcff', 1.5)
			);
		return (
			path('M89 64 Q96 55 102 63 Q104 67 100 66 Q94 63 90 67Z', ink) +
			line('M69 49 Q75 54 81 51 M104 47 Q111 48 117 43', '#8ee7fa', 2) +
			drop(74, 53, p.tears) +
			drop(113, 47, (p.tears + 0.5) % 1)
		);
	}
	if (p.fury !== undefined) {
		const crease = 'M-8 -2 Q-2 -2 -3 -8 M2 -8 Q1 -3 7 -4 M8 2 Q2 1 3 7 M-2 8 Q-1 2 -7 3';
		return (
			path('M86 64 Q96 56 106 60 Q101 71 93 68Z', ink) +
			path('M89 63 L94 62 L93 66Z M99 61 L104 60 L100 65Z', ivory) +
			group(
				`translate(59 21) rotate(-12) scale(${0.85 + 0.28 * p.fury})`,
				line(crease, '#fff1ce', 4.3) + line(crease, '#c93247', 2.6)
			)
		);
	}
	if (p.awe !== undefined) {
		const star = (x, y, scale) =>
			group(
				`translate(${x} ${y}) scale(${scale})`,
				path(
					'M0 -7 L2 -2 L6.5 0 L2 2 L0 8 L-2 2 L-6.5 0 L-2 -2Z',
					'#ffdb76',
					'stroke="#80552c" stroke-width="1.15"'
				)
			);
		return (
			`<ellipse cx="96" cy="63" rx="${1.8 + 2.3 * p.awe}" ry="${1.2 + 3.7 * p.awe}" fill="${ink}"/>` +
			star(50, 22, 0.08 + p.awe * (0.8 + 0.3 * p.sparkle)) +
			star(131, 22, 0.08 + p.awe * (0.7 - 0.2 * p.sparkle))
		);
	}
	return line('M96 58 Q96 63 91 62 M96 59 Q99 63 103 60', ink, small ? 2.2 : 1.5);
}

function head(cat, p, small = false) {
	const [, , coat, crown, shadow] = cat;
	// The low ear and forehead share one outside edge. The warm triangle is
	// the underside of the fold, with fur continuing over it from the crown.
	const face = path(
		'M38 46 Q41 34 50 31 Q64 25 86 24 Q97 21 105 24 Q115 24 123 36 L136 49 Q127 59 111 65 Q101 73 86 73 Q74 70 65 65 Q54 62 47 58 Q53 50 57 45 L52 42Z',
		coat,
		contour
	);
	const crownPatch = path(
		'M38 46 Q41 34 50 31 Q64 25 86 24 Q97 21 105 24 Q100 34 98 42 L96 54 Q91 40 79 33 Q74 29 69 32 Q59 40 54 41 Q49 41 45 37Z',
		crown
	);
	const folded = path('M38.5 45.5 Q41 39 44.7 37.1 Q49 39.8 54 41 Q46 44.1 38.5 45.5Z', ear);
	const upright = group(
		`rotate(${p.ear} 109 33)`,
		path('M99 32 Q105 17 116 6 Q121 5 122 35 L116 41Z', coat, contour) +
			path('M107 29 Q112 17 117 13 L118 32Z', ear)
	);
	const muzzle =
		path(
			'M82 55 Q84 51 91 52 Q96 49 101 53 Q108 51 112 56 Q115 62 107 65 Q100 69 92 66 Q81 66 82 60Z',
			ivory
		) + path('M92 54 Q96 52 100 54 L96 58Z', nose);
	const brows =
		line(`M64 ${42 - p.brow} Q71 36 80 ${40 + p.brow}`, shadow, 3.1) +
		line(`M102 ${37 + p.brow} Q110 30 118 ${34 - p.brow}`, shadow, 3.1);
	const whiskers = small
		? ''
		: line(
				'M85 58 Q73 53 58 54 M84 60 Q69 58 58 61 M109 55 Q120 47 130 46 M111 58 Q122 52 132 52',
				ivory,
				1.1
			);
	return (
		upright +
		face +
		crownPatch +
		folded +
		brows +
		eye(76, 47, 12, p.eye, p) +
		eye(110, 42, -14, p.eye * p.wink, p) +
		muzzle +
		expression(p, small) +
		whiskers +
		(p.mouth ? path('M93 62 Q99 66 104 61 Q100 73 93 62Z', ink) : '')
	);
}

function paw(p, small = false) {
	const pads = small ? '' : path('M-3 2 Q-3 -2 0 -2 Q4 -2 4 2 Q4 4 0 4 Q-3 4 -3 2Z', '#68584d');
	return group(
		`translate(${p.pawX} ${p.pawY}) rotate(${p.palm})`,
		path(
			'M-5 9 Q-5 5 -8 1 Q-11 -7 -7 -8 Q-5 -9 -3 -6 Q-3 -13 1 -12 Q4 -12 4 -7 Q8 -11 10 -7 Q12 -3 8 2 L5 10Z',
			ivory,
			contour
		) + pads
	);
}

function portraitDrawing(cat) {
	const p = { ...base, pawX: 130, pawY: 65, palm: 9 };
	// Wider cheek/eye shapes and fewer marks keep the 15 px group view legible.
	return head(cat, p, true) + paw(p, true);
}

export function portrait(cat) {
	return svg(96, 96, '32 -8 112 98', portraitDrawing(cat));
}

export function brandIcon(cat) {
	const tile = '<rect width="512" height="512" rx="100" fill="#fff4df"/>';
	const face = group(`scale(${512 / 112})`, group('translate(-33 14)', portraitDrawing(cat)));
	return svg(512, 512, '0 0 512 512', tile + face);
}

function thoughtBubble(t) {
	const dot = (x, y, r, color) => `<circle cx="${x}" cy="${y}" r="${r}" fill="${color}"/>`;
	const bubble = path(
		'M9 20 Q5 14 11 10 Q12 4 20 6 Q26 1 32 6 Q42 4 44 12 Q51 17 46 23 Q44 29 35 28 Q29 32 23 28 Q13 31 11 25 Q6 25 9 20Z',
		ivory,
		contour
	);
	const trail = dot(43, 33, 3, ink) + dot(43, 33, 1.9, ivory) + dot(47, 38, 1.6, ink);
	const dots = [17, 27, 37].map((x, i) => dot(x, 17, 2.2 + ripple(t - i / 3), '#5a5167')).join('');
	return bubble + trail + dots;
}

// The screen opens to the right so both forepaws and the keyboard stay visible.
function laptop() {
	return (
		path('M106 120 L116 90 Q117 87 120 87 L151 90 Q154 90 153 93 L142 126Z', '#526477', contour) +
		path('M111 118 L120 92 L149 94 L139 122Z', '#b4d8d5') +
		line('M120 103 l3 3 -5 2 M125 111 L133 112', '#527479', 1.7) +
		path('M76 134 L108 119 L142 125 L115 143 L77 140Z', '#b2c3cb', contour) +
		path('M83 134 L109 123 L132 126 L111 138Z', '#5b6879') +
		line('M92 133 L113 136 M99 129 L122 132 M106 126 L127 129', '#c6d1ce', 1.2) +
		line('M78 137 L114 141 L140 126', '#637286', 1.1)
	);
}

function typingPaws(cat, t) {
	function reaching(x, y, fromX, lift) {
		return (
			path(
				`M${fromX} 103 Q${fromX + 2} 116 ${x - 3} ${y - lift - 5} L${x + 2} ${y - lift} Q${fromX - 15} 125 ${fromX - 6} 108Z`,
				cat[2],
				contour
			) +
			group(
				`translate(${x} ${y - lift})`,
				path('M-7 -3 Q-6 -8 -1 -6 Q5 -7 9 -1 Q9 3 6 3 Q2 5 -4 2Z', ivory, contour)
			)
		);
	}
	return (
		reaching(114, 125, 108, 5 * ripple(2 * t)) + reaching(95, 131, 80, 5 * (1 - ripple(2 * t)))
	);
}

export function headDrawing(cat, pose) {
	const p = { ...base, ...pose };
	if (p.asleep) {
		p.eye = 0;
		p.head = -13;
	}
	const face = group(
		`translate(0 ${p.chin - 1.6 * p.breath}) rotate(${p.head} 92 56)`,
		head(cat, p)
	);
	// Compose the face directly. Extra space above the folded ear accommodates
	// the thought bubble, and the typing close-up looks over the laptop lid.
	if (p.thought !== undefined) {
		return (
			group('translate(-15 45) scale(1.15)', face) +
			group('translate(9 8) scale(1.15)', thoughtBubble(p.thought))
		);
	}
	const closeup = group('translate(-35 36) scale(1.32)', face);
	if (p.keys === undefined) return closeup;
	const cursor = ripple(2 * p.keys);
	const lid =
		path('M35 124 Q34 120 39 120 L123 120 Q127 120 126 124 L123 144 L39 144Z', '#65788a', contour) +
		path('M69 131 L75 127 L81 131 L75 135Z', '#dce7de') +
		line(`M29 124 l${-2 - 3 * cursor} -4 M132 125 l${5 - 3 * cursor} -4`, '#738493', 2);
	return closeup + lid;
}

export function drawing(cat, pose) {
	const p = { ...base, ...pose };
	const [, , coat, crown, shadow] = cat;
	if (p.asleep) {
		const body = path(
			'M31 122 Q32 95 62 88 Q91 80 111 103 Q133 118 123 137 Q113 147 74 145 L49 144 Q30 142 31 122Z',
			coat,
			contour
		);
		const back = path('M34 116 Q43 80 84 88 Q97 90 104 98 Q74 89 60 105 Q52 119 34 125Z', crown);
		const tucked = path(
			'M101 139 Q70 154 37 140 Q20 133 23 116 Q26 104 42 109 L36 114 L44 119 Q34 117 34 124 Q34 137 67 136Z',
			shadow,
			contour
		);
		const chin = group('translate(41 87) scale(.62) rotate(9 95 55)', head(cat, { ...p, eye: 0 }));
		return (
			group(`translate(0 ${-p.breath})`, body + back) +
			tucked +
			path('M100 139 Q106 130 115 132 Q123 132 125 141 Q119 145 101 143Z', ivory, contour) +
			chin
		);
	}
	const tail = group(
		`rotate(${p.tail} 53 132)`,
		path(
			'M58 136 Q36 146 20 134 Q6 122 17 106 Q20 100 25 96 Q30 89 24 87 Q20 85 12 88 L16 82 L10 77 Q24 71 33 79 Q45 91 30 105 Q19 119 26 126 Q34 135 54 126Z',
			coat,
			contour
		) + path('M11 77 Q24 72 30 79 Q22 77 17 82Z', crown)
	);
	const body = path(
		'M76 61 Q67 72 57 80 Q41 92 42 113 Q33 135 51 143 Q64 148 92 143 Q108 148 121 139 Q130 130 121 115 Q116 107 113 96 Q119 76 105 65Z',
		coat,
		contour
	);
	const back = path(
		'M75 64 Q67 81 56 87 Q47 95 44 110 Q54 105 59 99 Q65 93 72 93 Q74 80 84 69Z',
		crown
	);
	const leg = path('M50 134 Q43 119 55 109 Q70 95 80 106 Q88 115 76 137 L69 143Z', shadow);
	const toes = path(
		'M59 142 Q60 135 68 134 Q76 132 80 139 Q82 145 74 145 L60 145Z M88 142 Q88 135 94 133 Q102 132 106 141 L104 145 L89 145Z M109 142 Q112 135 119 135 Q126 136 126 142 Q124 146 109 145Z',
		ivory,
		contour
	);
	const chest = line('M88 112 Q91 127 89 135 M108 117 Q102 130 103 136', shadow, 2.2);
	const arm = path(
		`M108 85 Q111 99 109 107 Q116 103 ${p.pawX - 5} ${p.pawY + 4} L${p.pawX + 5} ${p.pawY + 7} Q120 111 111 119 Q105 125 99 118 Q97 109 102 99Z`,
		coat,
		contour
	);
	const face = group(`translate(0 ${p.chin - p.breath}) rotate(${p.head} 96 70)`, head(cat, p));
	const seated = tail + body + back + leg + chest + toes;
	if (p.keys !== undefined) return seated + face + laptop() + typingPaws(cat, p.keys);
	return seated + arm + face + paw(p) + (p.thought === undefined ? '' : thoughtBubble(p.thought));
}

export function svg(width, height, viewBox, content) {
	return `<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${height}" viewBox="${viewBox}">${content}</svg>\n`;
}
