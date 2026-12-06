/** Stored agent color keys and motion names used by the Myaaw mascot. */
export const BLOUB_MOODS = [
	'attentif',
	'blase',
	'colere',
	'confus',
	'curieux',
	'effraye',
	'excite',
	'fier',
	'heureux',
	'hilare',
	'mefiant',
	'neutre',
	'somnolent',
	'surpris',
	'timide',
	'triste',
	'thinking',
	'typing',
	'cry',
	'angry',
	'wow',
	'review-diff',
	'run-tests',
	'debug',
	'stretch',
	'read',
	'rain',
	'love',
	'firefly',
	'wash-face',
	'yarn'
] as const;

export type BloubMood = (typeof BLOUB_MOODS)[number];

export const BLOUB_CYCLES = [
	'idle',
	'idle2',
	'sitting',
	'loading',
	'notification',
	'sleep',
	'wink'
] as const;

export type BloubCycle = (typeof BLOUB_CYCLES)[number];

/**
 * The palette the artwork ships in, in picker order. These ids double as the
 * keys stored in the agent registry, so they must keep matching the file names
 * in `static/myaaw-mascot/` on both sides.
 */
export const BLOUB_COLORS = [
	'encre',
	'brun',
	'rouge',
	'orange',
	'ambre',
	'vert',
	'turquoise',
	'bleu',
	'violet',
	'rose',
	'gris',
	'creme'
] as const;

export type BloubColor = (typeof BLOUB_COLORS)[number];

/** Ink. Agents registered before colours existed resolve to this. */
export const BLOUB_DEFAULT_COLOR: BloubColor = 'encre';

/** Folds empty and unknown keys onto the default; use it on values read back from the API. */
export function colorOf(value: string | null | undefined): BloubColor {
	return BLOUB_COLORS.includes(value as BloubColor) ? (value as BloubColor) : BLOUB_DEFAULT_COLOR;
}

export type MascotFraming = 'full' | 'head';

export function profileSrc(color: BloubColor): string {
	return `/myaaw-mascot/${color}/profile.svg`;
}

export function mascotSrc(
	motion: BloubMood | BloubCycle,
	color: BloubColor,
	framing: MascotFraming,
	reduced: boolean
): string {
	if (framing === 'head' && motion === 'attentif') return profileSrc(color);
	const dir = `/myaaw-mascot/${color}${framing === 'head' ? '/head' : ''}`;
	return reduced ? `${dir}/still.svg#${motion}` : `${dir}/${motion}.gif`;
}
