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
		at: (t) => ({ raisedPaw: true, breath: ripple(t), eye: blink(t) })
	},
	idle2: {
		loop: true,
		seconds: 3,
		at: (t) => ({
			raisedPaw: true,
			ear: 9 * ripple(t),
			gaze: 1.4 * wave(t),
			head: 3 * wave(t),
			tail: 3 * wave(t)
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
			tail: 5 * wave(t)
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
			bell: t,
			head: -5 * ripple(t),
			ear: -11 * ripple(t),
			pawY: 83 - 18 * ease(t),
			palm: 12 * wave(t)
		})
	},
	sleep: {
		loop: true,
		seconds: 3,
		at: (t) => ({ asleep: t, breath: 1.8 * ripple(t), ear: 4 * ripple(t) })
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
	},
	'review-diff': {
		loop: true,
		seconds: 2.8,
		at: (t) => ({
			diff: ripple(t),
			head: 3 + 4 * wave(t),
			chin: 4 + 3 * ripple(t),
			gaze: 2.5 * wave(t),
			pawX: 107,
			pawY: 111 + 7 * ripple(t),
			palm: -25
		})
	},
	'run-tests': {
		seconds: 2.4,
		at: (t) => ({
			tests: t,
			head: -4 + 8 * ease(t),
			gaze: -2 + 4 * ease(t),
			pawX: 113 + 13 * ease(t),
			pawY: 99 + 12 * ripple(Math.min(1, Math.max(0, (t - 0.6) / 0.36))),
			palm: 15
		})
	},
	debug: {
		seconds: 2.4,
		at: (t) => ({
			lens: ease(t),
			head: -6 + 8 * ease(t),
			chin: 4 + 3 * ripple(t),
			gaze: -1 + 2 * ease(t),
			pawX: 126,
			pawY: 86 - 4 * ease(t),
			palm: 12
		})
	},
	stretch: {
		loop: true,
		seconds: 3,
		at: (t) => ({
			stretch: ripple(t),
			eye: 1 - 0.98 * ripple(t),
			ear: 8 * ripple(t),
			head: -5 * ripple(t),
			chin: -3 * ripple(t)
		})
	},
	read: {
		loop: true,
		seconds: 3.2,
		at: (t) => ({
			page: t,
			gaze: 2.4 * wave(t),
			chin: 3 + 3 * wave(t),
			head: 2 * wave(t),
			pawX: 117,
			pawY: 110 - 4 * ripple(t),
			palm: 18
		})
	},
	rain: {
		loop: true,
		seconds: 3,
		at: (t) => ({
			rain: t,
			ear: -8 + 12 * wave(t),
			head: -5 + 3 * wave(t),
			chin: 3 * ripple(t),
			gaze: -2.3 + 0.8 * wave(t),
			pawX: 105,
			pawY: 103
		})
	},
	love: {
		loop: true,
		seconds: 2.6,
		at: (t) => ({
			love: t,
			head: -3 + 3 * wave(t),
			chin: 2 + 2 * ripple(t),
			eye: 0.94 - 0.72 * ripple(t),
			gaze: -1.5,
			tail: 5 * wave(t)
		})
	},
	firefly: {
		loop: true,
		seconds: 3.2,
		at: (t) => {
			const catchUp = ease(Math.min(1, t / 0.36));
			const release = ease(Math.min(1, Math.max(0, (t - 0.54) / 0.4)));
			const cupped = catchUp - release;
			return {
				firefly: t,
				cupped,
				head: -5 + 9 * cupped,
				chin: 2 + 4 * cupped,
				gaze: 2.6 - 3.4 * cupped,
				eye: 1.16 - 0.28 * cupped,
				ear: 5 * wave(t),
				tail: 4 * wave(t)
			};
		}
	},
	'wash-face': {
		loop: true,
		seconds: 2.6,
		at: (t) => {
			const wash = ripple(t);
			return {
				wash,
				head: -1 - 5 * wash,
				chin: 2 * (1 - wash),
				wink: 1 - 0.97 * wash,
				gaze: 1.4,
				tail: 3 * wave(t)
			};
		}
	},
	yarn: {
		loop: true,
		seconds: 2.4,
		at: (t) => ({
			yarn: ripple(t),
			head: 2 + 5 * ripple(t),
			chin: 2 + 2 * ripple(t),
			gaze: -2 + 4 * ripple(t),
			ear: 6 * wave(t),
			tail: 5 * wave(t)
		})
	},
	sitting: {
		loop: true,
		seconds: 3.6,
		at: (t) => ({
			sitting: true,
			breath: 1.4 * ripple(t),
			eye: blink(t),
			head: -1.5 * ripple(t),
			tail: 2 * wave(t)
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
	if (p.wash !== undefined) {
		const lick = Math.max(0, 1 - 2 * p.wash);
		const tongue = group(
			`translate(98 61) scale(1 ${lick})`,
			path(
				'M-3 0 q4 0 7 -1 q2 11 -2 11 q-5 1 -5 -10Z',
				'#e88d94',
				'stroke="#80556a" stroke-width="1"'
			)
		);
		return (lick > 0 ? tongue : '') + line('M89 61 q4 3 7 -2 q4 3 8 0', ink, 1.5);
	}
	if (p.love !== undefined) {
		return (
			path(
				'M61 52 Q64 47 72 50 Q76 53 71 55 Q65 57 61 54Z M114 48 Q119 43 126 44 Q128 46 124 49 Q118 52 114 50Z',
				'#ec93a1'
			) +
			line('M65 53 l1 -2 M69 54 l1 -2 M119 48 l1 -2 M123 47 l1 -2', '#ae5366', 0.9) +
			line('M91 61 Q96 65 103 60', ink, 1.7)
		);
	}
	if (p.stretch !== undefined) {
		const opening = p.stretch;
		return (
			`<ellipse cx="96" cy="63" rx="${2 + 2 * opening}" ry="${1 + 5 * opening}" fill="${ink}"/>` +
			path(`M93 ${64 + 2 * opening} q3 -2 6 -1 q-2 ${4 * opening} -6 1Z`, nose)
		);
	}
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
		(p.firefly === undefined
			? ''
			: `<g fill="#fff2ab"><circle cx="${75 + p.gaze}" cy="45.8" r="1.4"/><circle cx="${109 + p.gaze}" cy="40.8" r="1.4"/></g>`) +
		muzzle +
		expression(p, small) +
		whiskers +
		(p.mouth ? path('M93 62 Q99 66 104 61 Q100 73 93 62Z', ink) : '') +
		(p.lens === undefined ? '' : magnifier(cat, p))
	);
}

function paw(p) {
	const pad = path('M-3 2 Q-3 -2 0 -2 Q4 -2 4 2 Q4 4 0 4 Q-3 4 -3 2Z', '#68584d');
	return group(
		`translate(${p.pawX} ${p.pawY}) rotate(${p.palm})`,
		path(
			'M-5 9 Q-5 5 -8 1 Q-11 -7 -7 -8 Q-5 -9 -3 -6 Q-3 -13 1 -12 Q4 -12 4 -7 Q8 -11 10 -7 Q12 -3 8 2 L5 10Z',
			ivory,
			contour
		) + pad
	);
}

function portraitDrawing(cat) {
	const p = { ...base, pawX: 130, pawY: 65, palm: 9 };
	// Wider cheek/eye shapes and fewer marks keep the 15 px group view legible.
	return head(cat, p, true) + paw(p);
}

export function portrait(cat) {
	return svg(96, 96, '32 -8 112 98', portraitDrawing(cat));
}

export function brandIcon(cat, { maskable = false } = {}) {
	const tile = `<rect width="512" height="512" rx="${maskable ? 0 : 100}" fill="#fff4df"/>`;
	const face = group(`scale(${512 / 112})`, group('translate(-33 14)', portraitDrawing(cat)));
	// Center the smaller portrait inside the circular safe zone for launcher masks.
	const portrait = maskable ? group('translate(64 64) scale(0.75)', face) : face;
	return svg(512, 512, '0 0 512 512', tile + portrait);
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

function sleepMarks(t) {
	const z = 'M-5 -5 H5 L-5 5 H5';
	const letter = line(z, '#39334c', 4.6) + line(z, '#eee1ae', 2.3);
	return [0, 1, 2]
		.map((i) => {
			const lift = ripple(t - i / 5);
			return group(
				`translate(${-i * 12 - lift} ${-i * 14 - 4 * lift}) scale(${0.64 + i * 0.25})`,
				letter
			);
		})
		.join('');
}

function typingAtLaptop(cat, t) {
	const keys =
		path('M72 101 H122 L129 113 H65Z', '#aebdca', contour) +
		line('M74 105 H120 M72 109 H122', '#556473', 1.6);
	const tap = (x, lift) => {
		const y = 104 - 5 * lift;
		return group(
			`translate(${x} 0)`,
			path(`M-6 88 Q-7 98 -5 ${y} Q0 ${y + 4} 5 ${y} Q3 99 3 93`, cat[2], contour) +
				group(
					`translate(0 ${y})`,
					path('M-6 1 Q-7 -4 -3 -5 Q0 -7 3 -5 Q7 -5 7 0 Q7 4 2 4 H-2 Q-6 4 -6 1Z', ivory, contour)
				)
		);
	};
	const beat = ripple(2 * t);
	// The viewer sees the lid from behind. The keyboard and paws sit beyond its top edge.
	const lid =
		path('M65 109 H129 Q132 109 132 112 L128 140 H66 L62 112 Q62 109 65 109Z', '#63798c', contour) +
		line('M66 112 H128', '#8da0b0', 1.2) +
		path('M93 124.5 l4 -3 4 3 -4 3Z', '#dce7de') +
		path('M61 140 H133 L130 144 H64Z', '#b7c7d0', contour);
	return keys + tap(84, beat) + tap(110, 1 - beat) + lid;
}

function ringingBell(t) {
	const swing = wave(2 * t) * (1 - t);
	const dome =
		'<circle cy="-9" r="2.6" fill="#f8cf63" stroke="#473548" stroke-width="1.8"/>' +
		group(
			`rotate(${-20 * swing} 0 5)`,
			'<circle cy="10" r="3.5" fill="#e9a243" stroke="#473548" stroke-width="1.8"/>'
		) +
		path('M-11 7 Q-8 5 -8 0 Q-8 -8 0 -9 Q8 -8 8 0 Q8 5 11 7 L11 9 H-11Z', '#f6c457', contour) +
		line('M-5 0 Q-5 -4 -2 -5', '#fff0cd', 1.8) +
		line('M-9 6 H9', '#ab702f', 1.4);
	const gap = 2 * Math.abs(swing);
	const strokes = `M${-13 - gap} -6 q-4 4 -3 8 M${13 + gap} -6 q4 4 3 8`;
	return (
		group(`rotate(${22 * swing} 0 -9)`, dome) +
		line(strokes, '#473548', 3.6) +
		line(strokes, '#ffe4a1', 1.8)
	);
}

function magnifier(cat, p) {
	const x = 117 - 7 * p.lens,
		y = 47 - 5 * p.lens;
	const scale = 1.1 + 0.38 * p.lens;
	return group(
		`translate(${x} ${y})`,
		line('M8 10 L17 32', ink, 5.5) +
			line('M9 12 L17 32', '#ad7551', 2.6) +
			`<circle r="13" fill="${cat[3]}" stroke="${ink}" stroke-width="2.6"/>` +
			group(`scale(${scale})`, eye(0, 0, -14, 1, p)) +
			line('M-8 -6 Q-6 -10 -2 -10', '#e6f4ef', 1.6)
	);
}

function diffSheets(scan) {
	const row = 10 + 10 * scan;
	return (
		path('M0 4 L31 0 L36 27 L5 31Z', '#f7d9cc', contour) +
		line('M7 12 l6 -1 M17 10 l8 -1 M9 19 l15 -2', '#a45554', 2.2) +
		path('M26 4 L62 7 L58 34 L22 30Z', '#e6f0da', contour) +
		line('M31 13 l7 1 M35 10 l-1 7 M42 15 l11 1 M30 23 l17 2', '#3a7255', 2.1) +
		line(`M58 ${row} l-4 2 3 3`, '#9a671c', 2)
	);
}

function testTiles(t) {
	return [0, 1, 2]
		.map((index) => {
			const turn = Math.min(1, Math.max(0, 5 * t - 1.5 * index - 0.25));
			const checked = turn >= 0.5;
			const tile = path(
				'M-5 -9 H5 Q9 -9 9 -5 V5 Q9 9 5 9 H-5 Q-9 9 -9 5 V-5 Q-9 -9 -5 -9Z',
				checked ? '#b4dfb2' : '#f7e9cf',
				contour
			);
			const mark = checked
				? line('M-5 0 l3 3 6 -7', '#265c40', 2.6)
				: '<circle r="2.4" fill="#8c755c"/>';
			return group(
				`translate(${10 + 22 * index} 10) scale(${Math.max(0.13, Math.abs(Math.cos(Math.PI * turn)))} 1)`,
				tile + mark
			);
		})
		.join('');
}

function bracketCard(progress) {
	const x = 8 + 34 * progress;
	return (
		path('M1 4 L50 0 L53 24 L3 28Z', '#e3eee7', contour) +
		line('M8 18 l6 -5 5 3 9 -8 4 2', '#668983', 1.8) +
		line('M40 6 l5 -0.5 1.5 12 -5 0.5', '#377a63', 2.6) +
		`<circle cx="${x}" cy="${18 - 8 * progress}" r="2.4" fill="#d58b3a"/>`
	);
}

function book(t) {
	const turn = ease(Math.min(1, Math.max(0, (t - 0.42) / 0.42)));
	const edge = 57 - 52 * turn;
	const lift = 14 * Math.sin(Math.PI * turn);
	return (
		path('M0 8 Q14 2 30 10 Q43 1 61 3 L61 26 Q44 24 31 32 Q16 27 1 30Z', '#ac6955', contour) +
		path('M2 5 Q17 0 30 8 Q44 0 59 1 L58 23 Q43 22 30 29 Q14 23 3 26Z', ivory, contour) +
		line(
			'M30 9 l0 19 M8 12 q9 -2 16 2 M8 17 q8 -1 15 2 M38 12 l13 -3 M38 17 l12 -2',
			'#a58566',
			1.3
		) +
		path(
			`M30 9 Q${(edge + 30) / 2} ${3 - lift} ${edge} ${3 - lift} L${edge} ${23 - lift} Q40 21 30 28Z`,
			'#fff7df',
			'stroke="#a58566" stroke-width="1.1"'
		)
	);
}

function rainShower(t, fall) {
	const cloud =
		path(
			'M13 34 C0 34 0 17 13 15 C15 6 24 3 31 8 C39 -1 53 4 55 15 C70 13 76 30 63 34 Q54 37 45 34 Q36 39 27 35Z',
			'#b6cbda',
			'stroke="#30495c" stroke-width="2" stroke-linejoin="round"'
		) +
		path(
			'M7 28 Q17 32 23 27 Q31 32 39 27 Q52 31 61 25 Q66 26 69 23 Q70 34 60 34 Q51 35 45 33 Q35 37 27 33 Q11 36 7 28Z',
			'#7f9fb6'
		) +
		line('M16 17 Q18 10 25 11 M34 10 Q41 5 46 10', '#e7f2f3', 2);
	const streaks = [17, 28, 40, 52, 63]
		.map((x, i) => {
			return [0, 0.5]
				.map((offset) => {
					const phase = (2 * t + 0.21 * i + offset) % 1;
					const length = 3 + 8 * Math.sin(Math.PI * phase);
					const d = `M${x - 12 * phase} ${38 + fall * phase} l${-0.38 * length} ${length}`;
					return line(d, '#326789', 3.7) + line(d, '#71c5e4', 1.9);
				})
				.join('');
		})
		.join('');
	return streaks + cloud;
}

function puddle(t) {
	const rippleWidth = 3 + 10 * ripple(2 * t);
	const splash = 4 + 5 * ripple(2 * t);
	return (
		path(
			'M7 139 Q9 135 20 135 Q27 130 38 134 Q51 134 53 138 Q54 143 40 144 Q30 148 18 145 Q6 145 7 139Z',
			'#99d5e4',
			'stroke="#3c7089" stroke-width="1.6"'
		) +
		`<ellipse cx="28" cy="139" rx="${rippleWidth}" ry="${1 + rippleWidth / 6}" fill="none" stroke="#508aa6" stroke-width="1.6"/>` +
		line(`M24 135 l-4 ${-splash} M30 133 l3 ${-splash - 2} M35 135 l4 -4`, '#4590b2', 2.4)
	);
}

function floatingHearts(t) {
	return [
		[12, 34, 0.72],
		[28, 25, 1.1],
		[45, 21, 0.66]
	]
		.map(([x, y, size], index) => {
			const phase = (t + index / 3) % 1;
			const scale = size * (0.12 + 0.91 * Math.sin(Math.PI * phase));
			return group(
				`translate(${x + 2 * wave(phase)} ${y - 14 * phase}) rotate(${-10 + 12 * wave(phase)}) scale(${scale})`,
				path(
					'M0 8 C-3 6 -11 1 -10 -5 C-9 -11 -3 -11 0 -6 C5 -12 12 -9 11 -3 C11 1 5 6 0 8Z',
					'#ee708c',
					'stroke="#854355" stroke-width="1.5"'
				) + line('M-7 -4 Q-7 -7 -4 -7', '#ffe1dc', 1.4)
			);
		})
		.join('');
}

// The back of a paw, with the wrist entering at the left and toes pointing right.
function closedPaw(x, y, angle, scale = 1) {
	return group(
		`translate(${x} ${y}) rotate(${angle}) scale(${scale})`,
		path(
			'M-6 -5 Q-2 -7 1 -7 Q5 -10 8 -6 Q12 -6 12 -2 Q15 1 11 4 Q10 8 5 8 Q0 8 -5 5 Q-8 1 -6 -5Z',
			ivory,
			contour
		) + line('M7 -5 Q9 -4 9 -2 M10 1 Q11 2 10 4', '#ad8a70', 1.05)
	);
}

function huggingPaws(cat, t) {
	// Both elbows bend across the chest. Rotate each complete limb at its own
	// shoulder so the cream tip stays attached when the cat squeezes the hug.
	const foreleg = (fur, highlight = '') =>
		path(
			'M-4 -3 C-11 -3 -12 10 -9 18 C-7 27 1 29 9 24 Q22 17 34 3 L28 -5 Q16 3 5 10 Q5 -1 -4 -3Z',
			fur,
			contour
		) +
		highlight +
		closedPaw(32, -1, -32, 0.91);
	const squeeze = ripple(t);
	const elbow = path('M-5 2 Q-10 8 -6 18 Q-3 25 4 23 Q-2 20 -3 14 Q-4 9 -2 4Z', cat[3]);
	const far = group(`translate(72 83) rotate(${8 - 7 * squeeze})`, foreleg(cat[2], elbow));
	const near = group(`translate(111 88) scale(-1 1) rotate(${5 - 6 * squeeze})`, foreleg(cat[3]));
	return far + near;
}

function reachingPaw(fur, curve, x, y, angle) {
	// Rounded shoulder, elbow and wrist share a continuous silhouette.
	const limb = curve + ` ${x} ${y}`;
	return line(limb, '#272337', 14) + line(limb, fur, 10.5) + closedPaw(x, y, angle, 0.83);
}

function glowBug(x, y, t, scale = 1) {
	const flap = 0.6 + 0.4 * ripple(4 * t);
	const body = path(
		'M-4 1 Q-4 -3 0 -4 Q4 -3 5 0 Q6 5 2 8 Q-1 9 -4 1Z',
		'#ffe667',
		'stroke="#705332" stroke-width="1.4"'
	);
	const wings = group(
		`scale(1 ${flap})`,
		path(
			'M0 -2 C-4 -5 -13 -14 -13 -6 Q-13 1 0 -2Z M1 -2 C4 -8 13 -15 13 -7 Q13 -1 1 -2Z',
			'#def5ed',
			'stroke="#53776c" stroke-width="1.3"'
		)
	);
	return group(
		`translate(${x} ${y}) rotate(${-18 + 12 * wave(t)}) scale(${scale})`,
		`<ellipse cy="4" rx="${7 + 1.5 * ripple(2 * t)}" ry="8" fill="#fff1a8"/>` +
			wings +
			body +
			line('M0 -5 l-3 -4 M1 -5 l2 -4', '#55453d', 1.1) +
			'<circle cx="0" cy="-3" r="2.5" fill="#55453d"/>' +
			line('M-2 1 l2 2', '#fffbe0', 1.4)
	);
}

function catchingFirefly(cat, p) {
	const gap = 13 * (1 - p.cupped);
	const x = 96 - gap,
		y = 88 + 7 * (1 - p.cupped);
	const far = reachingPaw(cat[2], 'M74 82 Q68 107 80 107 Q86 105', x, y, -55);
	const near = reachingPaw(cat[3], 'M109 83 Q120 104 113 106 Q112 105', 108 + gap, y + 3, -116);
	const bugX = 101 + (1 - p.cupped) * (27 + 10 * wave(p.firefly));
	const bugY = 81 - (1 - p.cupped) * (53 + 9 * wave(p.firefly));
	return far + glowBug(bugX, bugY, p.firefly) + near;
}

function washPaw(cat, wash) {
	const x = 103 + 12 * wash,
		y = 70 - 18 * wash;
	return reachingPaw(cat[3], 'M108 88 Q121 108 123 90 Q124 83', x, y, -110);
}

function yarnBall(x, y, travel) {
	const ball =
		path(
			'M-13 0 C-14 -8 -7 -14 1 -14 C10 -14 15 -7 14 2 C13 10 6 15 -2 14 C-9 14 -14 8 -13 0Z',
			'#e89779',
			'stroke="#703e43" stroke-width="1.8"'
		) +
		line(
			'M-10 -7 Q-5 -3 7 -10 M-12 -3 Q-6 1 11 -7 M-12 2 Q-4 5 13 -2 M-10 8 Q-1 9 12 4 M-6 11 Q0 8 2 4 M-2 13 Q4 10 7 4 M4 12 Q9 8 11 4',
			'#985651',
			1.55
		);
	return (
		line(`M${x - 4} ${y + 11} q-12 6 -20 3 t-19 0 q-7 3 -11 -1`, '#a75b57', 2.2) +
		group(`translate(${x} ${y}) rotate(${105 * travel})`, ball)
	);
}

function stretchingCat(cat, p) {
	const [, , coat, crown, shadow] = cat;
	const reach = 9 * p.stretch,
		lift = 11 * p.stretch;
	const tail = path(
		`M43 93 Q19 97 15 76 Q12 ${56 - lift} 24 ${38 - lift} L19 ${32 - lift} L28 ${33 - lift} L32 ${27 - lift} Q38 ${40 - lift} 28 56 Q12 86 44 81Z`,
		coat,
		contour
	);
	const body = path(
		`M31 97 Q25 ${62 - lift} 51 ${63 - lift} Q65 ${61 - lift} 77 85 Q90 103 111 102 L117 119 Q92 124 69 109 Q62 124 49 135 L31 135 Q39 121 40 112 Q31 109 31 97Z`,
		coat,
		contour
	);
	const saddle = path(
		`M30 88 Q32 ${64 - lift} 52 ${65 - lift} Q64 ${63 - lift} 74 82 Q62 75 56 79 Q40 76 30 96Z`,
		crown
	);
	function foreleg(x, y, color) {
		return (
			path(
				`M82 101 Q91 115 ${x} ${y} l8 1 Q${x + 12} ${y - 6} ${x + 4} ${y - 8} L102 101Z`,
				color,
				contour
			) + path(`M${x - 1} ${y - 1} q1 -9 9 -6 q6 1 6 7 q-6 4 -15 2Z`, ivory, contour)
		);
	}
	return (
		tail +
		body +
		saddle +
		path('M31 134 q1 -6 9 -5 q6 0 7 6 l-16 1Z', ivory, contour) +
		foreleg(117 + reach, 132, shadow) +
		foreleg(125 + reach, 139, coat) +
		group(
			`translate(${44 + 0.4 * reach} ${62 + 0.5 * reach}) scale(.76) rotate(${7 + 5 * p.stretch} 95 55)`,
			head(cat, p)
		)
	);
}

// The reading tail curls around the left haunch and lays its notched tip over the spine.
function readingTail(cat, t) {
	const tip = 109 + 5 * ripple(t);
	return path(
		`M48 117 Q28 115 24 130 Q19 149 53 149 Q79 149 ${tip} 136 L${tip - 5} 133 L${tip - 2} 128 Q74 142 52 139 Q32 139 36 131 Q40 126 47 130Z`,
		cat[2],
		contour
	);
}

export function headDrawing(cat, pose) {
	const p = { ...base, ...pose };
	if (p.asleep !== undefined) {
		p.eye = 0;
		p.head = -13;
	}
	const face = group(
		`translate(0 ${p.chin - 1.6 * p.breath}) rotate(${p.head} 92 56)`,
		head(cat, p)
	);
	if (p.asleep !== undefined)
		return (
			group('translate(-30 46) scale(1.24)', face) + group('translate(47 51)', sleepMarks(p.asleep))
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
	if (p.bell !== undefined)
		return closeup + group('translate(34 36) scale(1.14)', ringingBell(p.bell));
	if (p.love !== undefined)
		return closeup + group('translate(16 28) scale(1.22)', floatingHearts(p.love));
	if (p.firefly !== undefined) {
		const x = 132 - 36 * p.cupped + 4 * wave(p.firefly) * (1 - p.cupped);
		const y = 36 + 69 * p.cupped - 7 * wave(p.firefly);
		return closeup + glowBug(x, y, p.firefly, 1.18);
	}
	if (p.wash !== undefined)
		return (
			closeup +
			group(
				'translate(-35 36) scale(1.32)',
				closedPaw(103 + 12 * p.wash, 70 - 18 * p.wash, -110, 0.9)
			)
		);
	if (p.yarn !== undefined)
		return group('translate(-31 22) scale(1.26)', face) + yarnBall(69 + 43 * p.yarn, 133, p.yarn);
	if (p.diff !== undefined)
		return closeup + group('translate(49 110) scale(1.03)', diffSheets(p.diff));
	if (p.tests !== undefined) return closeup + group('translate(48 123)', testTiles(p.tests));
	if (p.lens !== undefined)
		return closeup + group('translate(38 117) scale(.95)', bracketCard(p.lens));
	if (p.page !== undefined) return closeup + group('translate(40 108) scale(1.28)', book(p.page));
	if (p.rain !== undefined)
		return (
			group('translate(6 9)', rainShower(p.rain, 40)) + group('translate(-4 55) scale(1.13)', face)
		);
	if (p.keys === undefined) return closeup;
	const cursor = ripple(2 * p.keys);
	const lid =
		path('M35 124 Q34 120 39 120 L123 120 Q127 120 126 124 L123 144 L39 144Z', '#65788a', contour) +
		path('M74.5 132 l6 -4 6 4 -6 4Z', '#dce7de') +
		line(`M29 124 l${-2 - 3 * cursor} -4 M132 125 l${5 - 3 * cursor} -4`, '#738493', 2);
	return closeup + lid;
}

export function drawing(cat, pose) {
	const p = { ...base, ...pose };
	const [, , coat, crown, shadow] = cat;
	if (p.stretch !== undefined) return stretchingCat(cat, p);
	if (p.asleep !== undefined) {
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
			chin + group('translate(112 84)', sleepMarks(p.asleep))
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
	const chestEdge = p.raisedPaw
		? 'L104 143 Q100 129 105 115 Q111 105 113 96 Q117 81 110 69 L105 65Z'
		: 'Q108 148 121 139 Q130 130 121 115 Q116 107 113 96 Q119 76 105 65Z';
	const body = path(
		'M76 61 Q67 72 57 80 Q41 92 42 113 Q33 135 51 143 Q64 148 92 143 ' + chestEdge,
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
	if (p.sitting) {
		const forelegs = line(
			'M80 102 Q85 118 83 137 M99 101 Q95 118 98 139 M114 99 Q110 119 113 138',
			shadow,
			1.8
		);
		const restingPaws = path(
			'M59 142 Q60 135 68 134 Q76 133 80 140 L79 144 Q70 147 59 144Z M81 142 Q81 135 87 134 Q94 132 98 140 L97 145 Q87 147 81 145Z M98 142 Q99 135 105 134 Q112 133 115 141 L114 145 Q105 147 98 145Z M115 141 Q117 135 122 135 Q127 136 126 142 Q124 145 115 144Z',
			ivory,
			contour
		);
		return tail + body + back + leg + forelegs + restingPaws + face;
	}
	if (p.raisedPaw) {
		// Draw the far limbs first so the chest hides the root of the lifted foreleg.
		const farHaunch = path(
			'M100 102 Q114 100 121 115 Q133 136 120 141 Q111 145 98 140Z',
			shadow,
			contour
		);
		const liftedForeleg = path(
			'M100 112 Q114 105 118 85 L120 77 L130 79 C128 93 126 102 121 106 C117 111 110 113 104 120Z',
			coat,
			contour
		);
		const plantedForeleg = line('M79 106 Q85 112 89 136', shadow, 1.8);
		const raisedPalm = paw({ ...p, pawX: 125, pawY: 73, palm: 8 });
		return (
			tail + farHaunch + liftedForeleg + body + back + leg + plantedForeleg + toes + face + raisedPalm
		);
	}
	const seated = (p.page === undefined ? tail : '') + body + back + leg + chest + toes;
	if (p.thought !== undefined) {
		// The elbow is below the wrist in this pose. Give the bent foreleg its
		// own silhouette so its edges cannot cross on the way back from the chin.
		const foreleg = path(
			'M111 84 C119 85 122 99 119 110 C117 119 112 123 106 121 C101 120 99 114 98 107 L94 78 Q98 75 104 77 L109 99 Q108 90 111 84Z',
			coat,
			contour
		);
		const chinPaw = closedPaw(99, 73, -93, 0.88);
		return seated + foreleg + face + chinPaw + thoughtBubble(p.thought);
	}
	if (p.love !== undefined || p.firefly !== undefined) {
		const hindFeet = path(
			'M59 142 Q60 135 68 134 Q76 132 80 139 Q82 145 74 145 L60 145Z M109 142 Q112 135 119 135 Q126 136 126 142 Q124 146 109 145Z',
			ivory,
			contour
		);
		const sitting = tail + body + back + leg + hindFeet + face;
		if (p.love !== undefined)
			return sitting + huggingPaws(cat, p.love) + group('translate(4 6)', floatingHearts(p.love));
		return sitting + catchingFirefly(cat, p);
	}
	if (p.wash !== undefined) return seated + face + washPaw(cat, p.wash);
	if (p.yarn !== undefined)
		return (
			seated +
			face +
			yarnBall(113 + 25 * p.yarn, 137, p.yarn) +
			reachingPaw(
				crown,
				'M107 89 Q101 109 109 114 Q111 117',
				113 + 11 * p.yarn,
				123 - 13 * p.yarn,
				65 - 46 * p.yarn
			)
		);
	if (p.keys !== undefined) return seated + face + typingAtLaptop(cat, p.keys);
	if (p.diff !== undefined)
		return (
			seated + arm + face + group('translate(78 103) scale(1.05)', diffSheets(p.diff)) + paw(p)
		);
	if (p.tests !== undefined)
		return (
			seated + arm + face + group('translate(72 112) scale(1.04)', testTiles(p.tests)) + paw(p)
		);
	if (p.lens !== undefined)
		return seated + arm + face + paw(p) + group('translate(95 109)', bracketCard(p.lens));
	if (p.page !== undefined)
		return (
			seated +
			arm +
			face +
			paw(p) +
			group('translate(78 111) scale(1.08)', book(p.page)) +
			readingTail(cat, p.page)
		);
	if (p.rain !== undefined)
		return (
			group('translate(3 3)', rainShower(p.rain, 87)) +
			puddle(p.rain) +
			group('translate(34 27) scale(.83)', seated + arm + face + paw(p))
		);
	const gesturing = seated + arm + face + paw(p);
	if (p.bell !== undefined) return gesturing + group('translate(27 23)', ringingBell(p.bell));
	return gesturing;
}

export function svg(width, height, viewBox, content) {
	return `<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${height}" viewBox="${viewBox}">${content}</svg>\n`;
}
