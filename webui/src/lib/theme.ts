import type { LucideIcon } from '$lib/types/icons';
import {
	Accessibility,
	Activity,
	BookOpen,
	CloudFog,
	Columns3,
	Contrast,
	Film,
	Grid3x3,
	Layers,
	Monitor,
	Moon,
	MoonStar,
	PawPrint,
	PenLine,
	Radar,
	ScanLine,
	Sparkles,
	Sun,
	SunMedium,
	Terminal,
	Type
} from 'lucide-svelte';
import { resetMode, setMode, setTheme, theme as activeTheme } from 'mode-watcher';
import { queueSettingsPatch } from '$lib/stores/settingsSync.svelte';

import { BLOUB_COLORS, BLOUB_DEFAULT_COLOR, type BloubColor } from '$lib/bloub';
import mascotPalette from '$lib/mascot-palette.json';

/** The active appearance's mascot, using the same coat keys as the artwork. */
export function currentMascotColor(): BloubColor {
	const id = activeTheme.current;
	return (
		BLOUB_COLORS.find((color) => mascotPalette[color].name.toLowerCase() === id) ??
		BLOUB_DEFAULT_COLOR
	);
}

export type ThemeMode = 'light' | 'dark' | 'system';

type MascotThemeId =
	| 'myaaw'
	| 'brumek'
	| 'ruzai'
	| 'jingko'
	| 'ambril'
	| 'lumutri'
	| 'toskir'
	| 'nilaru'
	| 'ulvio'
	| 'rosumi'
	| 'kelun'
	| 'kremilu';

/**
 * A named theme is a `data-theme` value layered on top of a fixed mode. The
 * matching `:root[data-theme='…']` block in `app.css` restyles tokens (and, for
 * a few, the page background or the typeface), so adding a theme is usually a
 * registry entry here plus one CSS block — no component markup changes.
 * Translucent themes (glass, mist) share the named `frost-*` surface classes,
 * and only `terminal` needs a variant, because it re-reads the transcript.
 */
export type ThemeId =
	| MascotThemeId
	| 'canvas'
	| 'obsidian'
	| 'phosphor'
	| 'radar'
	| 'dot-matrix'
	| 'glass'
	| 'carbon'
	| 'terminal'
	| 'paper'
	| 'blueprint'
	| 'graphite'
	| 'slate'
	| 'typewriter'
	| 'kontras'
	| 'kontras-light'
	| 'noir'
	| 'redup'
	| 'mist';

/**
 * Three colours that stand in for a theme in the Settings preview: its page, a
 * sheet above it, and the accent. Kept here next to the theme it describes so a
 * new entry cannot be added without one.
 */
export interface ThemeSwatch {
	bg: string;
	card: string;
	accent: string;
}

/**
 * One selectable appearance, offered in Settings and the command palette. The
 * plain Light, Dark and System entries are modes with no custom theme; the rest
 * set `data-theme` and switch to the mode they are designed for.
 */
export interface AppearanceOption {
	id: string;
	labelKey: string;
	mode: ThemeMode;
	theme: '' | ThemeId;
	aliases: string[];
	icon: LucideIcon;
	swatch: ThemeSwatch;
	/** Mascot coat key (`profile.svg`) for Myaaw-family themes. */
	mascotColor?: BloubColor;
}

function mascotColorForTheme(id: MascotThemeId): BloubColor {
	return (
		BLOUB_COLORS.find((color) => mascotPalette[color].name.toLowerCase() === id) ??
		BLOUB_DEFAULT_COLOR
	);
}

function mascotTheme(
	id: MascotThemeId,
	mode: 'light' | 'dark',
	swatch: ThemeSwatch,
	aliases: string[]
): AppearanceOption {
	return {
		id,
		theme: id,
		labelKey: `myaaw.settings.theme_${id}`,
		mode,
		swatch,
		icon: PawPrint,
		mascotColor: mascotColorForTheme(id),
		aliases: [id, ...aliases]
	};
}

export const APPEARANCE: AppearanceOption[] = [
	mascotTheme('myaaw', 'dark', { bg: '#171d30', card: '#242c45', accent: '#edc76b' }, [
		'midnight ink',
		'biru tinta',
		'gold eyes',
		'mata emas'
	]),
	mascotTheme('brumek', 'light', { bg: '#f2e4d8', card: '#fff5e9', accent: '#784929' }, [
		'chestnut',
		'cokelat',
		'brown'
	]),
	mascotTheme('ruzai', 'dark', { bg: '#2f1b24', card: '#432530', accent: '#f09891' }, [
		'brick red',
		'merah bata'
	]),
	mascotTheme('jingko', 'light', { bg: '#fceddd', card: '#fff8eb', accent: '#98451e' }, [
		'persimmon',
		'jingga',
		'orange'
	]),
	mascotTheme('ambril', 'light', { bg: '#f8efce', card: '#fff8e6', accent: '#835614' }, [
		'amber',
		'kuning madu'
	]),
	mascotTheme('lumutri', 'dark', { bg: '#172820', card: '#22392b', accent: '#9bcd91' }, [
		'moss green',
		'hijau lumut'
	]),
	mascotTheme('toskir', 'light', { bg: '#def1ec', card: '#f4fbf7', accent: '#176662' }, [
		'turquoise',
		'toska'
	]),
	mascotTheme('nilaru', 'dark', { bg: '#15263c', card: '#203653', accent: '#96c3ef' }, [
		'indigo blue',
		'biru nila'
	]),
	mascotTheme('ulvio', 'dark', { bg: '#241d32', card: '#342844', accent: '#c9a9e6' }, [
		'violet',
		'ungu'
	]),
	mascotTheme('rosumi', 'light', { bg: '#f6e4ec', card: '#fff5f8', accent: '#89415f' }, [
		'rose',
		'merah muda',
		'pink'
	]),
	mascotTheme('kelun', 'dark', { bg: '#222831', card: '#313943', accent: '#bbc9d8' }, [
		'slate gray',
		'abu-abu',
		'gray'
	]),
	mascotTheme(
		'kremilu',
		'light',
		{ bg: 'oklch(0.96 0.013 82)', card: 'oklch(0.985 0.008 82)', accent: 'oklch(0.34 0.03 55)' },
		['cream', 'krem', 'wheat', 'gandum']
	),
	{
		id: 'canvas',
		labelKey: 'myaaw.settings.theme_canvas',
		mode: 'light',
		theme: 'canvas',
		aliases: ['canvas', 'kanvas', 'putih', 'white', 'hairline', 'clean'],
		icon: Columns3,
		swatch: {
			bg: 'oklch(1 0 0)',
			card: 'oklch(1 0 0)',
			accent: 'oklch(0.188 0.013 248)'
		}
	},
	{
		id: 'light',
		labelKey: 'myaaw.settings.theme_light',
		mode: 'light',
		theme: '',
		aliases: ['light', 'terang'],
		icon: Sun,
		swatch: { bg: 'oklch(1 0 0)', card: 'oklch(0.96 0 0)', accent: 'oklch(0.205 0 0)' }
	},
	{
		id: 'paper',
		labelKey: 'myaaw.settings.theme_paper',
		mode: 'light',
		theme: 'paper',
		aliases: ['paper', 'kertas', 'read', 'baca', 'sepia'],
		icon: BookOpen,
		swatch: {
			bg: 'oklch(0.975 0.008 85)',
			card: 'oklch(0.995 0.004 85)',
			accent: 'oklch(0.24 0.014 70)'
		}
	},
	{
		id: 'slate',
		labelKey: 'myaaw.settings.theme_slate',
		mode: 'light',
		theme: 'slate',
		aliases: ['slate', 'cool', 'dingin', 'grey', 'abu'],
		icon: Layers,
		swatch: {
			bg: 'oklch(0.965 0.006 250)',
			card: 'oklch(0.995 0.002 250)',
			accent: 'oklch(0.22 0.012 250)'
		}
	},
	{
		id: 'graphite',
		labelKey: 'myaaw.settings.theme_graphite',
		mode: 'light',
		theme: 'graphite',
		aliases: ['graphite', 'grafit', 'print', 'printout', 'cetak'],
		icon: PenLine,
		swatch: { bg: 'oklch(0.965 0 0)', card: 'oklch(1 0 0)', accent: 'oklch(0.17 0 0)' }
	},
	{
		id: 'typewriter',
		labelKey: 'myaaw.settings.theme_typewriter',
		mode: 'light',
		theme: 'typewriter',
		aliases: ['typewriter', 'mesin tik', 'mono', 'light terminal'],
		icon: Type,
		swatch: { bg: 'oklch(0.985 0 0)', card: 'oklch(1 0 0)', accent: 'oklch(0.16 0 0)' }
	},
	{
		id: 'dot-matrix',
		labelKey: 'myaaw.settings.theme_dot_matrix',
		mode: 'light',
		theme: 'dot-matrix',
		aliases: [
			'dot matrix',
			'matriks titik',
			'lcd',
			'casio',
			'gameboy',
			'olive',
			'retro',
			'cassette'
		],
		icon: ScanLine,
		swatch: {
			bg: 'oklch(0.855 0.036 126)',
			card: 'oklch(0.88 0.032 126)',
			accent: 'oklch(0.22 0.038 134)'
		}
	},
	{
		id: 'kontras-light',
		labelKey: 'myaaw.settings.theme_kontras_light',
		mode: 'light',
		theme: 'kontras-light',
		aliases: ['contrast light', 'kontras terang', 'accessibility', 'aksesibilitas'],
		icon: SunMedium,
		swatch: { bg: 'oklch(1 0 0)', card: 'oklch(0.93 0 0)', accent: 'oklch(0 0 0)' }
	},
	{
		id: 'mist',
		labelKey: 'myaaw.settings.theme_mist',
		mode: 'light',
		theme: 'mist',
		aliases: ['mist', 'kabut', 'frosted light', 'glass light'],
		icon: CloudFog,
		swatch: {
			bg: 'oklch(0.94 0.006 250)',
			card: 'oklch(1 0 0)',
			accent: 'oklch(0.2 0.01 250)'
		}
	},
	{
		id: 'dark',
		labelKey: 'myaaw.settings.theme_dark',
		mode: 'dark',
		theme: '',
		aliases: ['dark', 'gelap'],
		icon: Moon,
		swatch: { bg: 'oklch(0.145 0 0)', card: 'oklch(0.21 0 0)', accent: 'oklch(0.985 0 0)' }
	},
	{
		id: 'obsidian',
		labelKey: 'myaaw.settings.theme_obsidian',
		mode: 'dark',
		theme: 'obsidian',
		aliases: ['obsidian', 'hitam', 'black', 'hairline', 'oled'],
		icon: Columns3,
		swatch: {
			bg: 'oklch(0 0 0)',
			card: 'oklch(0 0 0)',
			accent: 'oklch(0.932 0.003 230)'
		}
	},
	{
		id: 'phosphor',
		labelKey: 'myaaw.settings.theme_phosphor',
		mode: 'dark',
		theme: 'phosphor',
		aliases: ['phosphor', 'fosfor', 'amber', 'crt', 'cassette', 'retro', 'telemetry'],
		icon: Activity,
		swatch: {
			bg: 'oklch(0.135 0.014 68)',
			card: 'oklch(0.18 0.02 68)',
			accent: 'oklch(0.82 0.155 74)'
		}
	},
	{
		id: 'radar',
		labelKey: 'myaaw.settings.theme_radar',
		mode: 'dark',
		theme: 'radar',
		aliases: ['radar', 'oscilloscope', 'osiloskop', 'green crt', 'p31', 'cassette'],
		icon: Radar,
		swatch: {
			bg: 'oklch(0.13 0.018 152)',
			card: 'oklch(0.175 0.024 152)',
			accent: 'oklch(0.82 0.165 152)'
		}
	},
	{
		id: 'carbon',
		labelKey: 'myaaw.settings.theme_carbon',
		mode: 'dark',
		theme: 'carbon',
		aliases: ['carbon', 'karbon', 'black', 'hitam', 'amoled', 'oled'],
		icon: Contrast,
		swatch: { bg: 'oklch(0 0 0)', card: 'oklch(0.09 0 0)', accent: 'oklch(0.985 0 0)' }
	},
	{
		id: 'noir',
		labelKey: 'myaaw.settings.theme_noir',
		mode: 'dark',
		theme: 'noir',
		aliases: ['noir', 'grain', 'film', 'texture', 'tekstur'],
		icon: Film,
		swatch: { bg: 'oklch(0.14 0 0)', card: 'oklch(0.18 0 0)', accent: 'oklch(0.97 0 0)' }
	},
	{
		id: 'redup',
		labelKey: 'myaaw.settings.theme_redup',
		mode: 'dark',
		theme: 'redup',
		aliases: ['dim', 'redup', 'night', 'malam', 'low contrast'],
		icon: MoonStar,
		swatch: { bg: 'oklch(0.19 0 0)', card: 'oklch(0.23 0 0)', accent: 'oklch(0.88 0 0)' }
	},
	{
		id: 'kontras',
		labelKey: 'myaaw.settings.theme_kontras',
		mode: 'dark',
		theme: 'kontras',
		aliases: ['contrast', 'kontras', 'accessibility', 'aksesibilitas', 'high contrast'],
		icon: Accessibility,
		swatch: { bg: 'oklch(0 0 0)', card: 'oklch(0.14 0 0)', accent: 'oklch(1 0 0)' }
	},
	{
		id: 'blueprint',
		labelKey: 'myaaw.settings.theme_blueprint',
		mode: 'dark',
		theme: 'blueprint',
		aliases: ['blueprint', 'cetak biru', 'grid', 'grid paper', 'blue'],
		icon: Grid3x3,
		swatch: {
			bg: 'oklch(0.16 0.008 255)',
			card: 'oklch(0.19 0.01 255)',
			accent: 'oklch(0.985 0 0)'
		}
	},
	{
		id: 'terminal',
		labelKey: 'myaaw.settings.theme_terminal',
		mode: 'dark',
		theme: 'terminal',
		aliases: ['terminal', 'mono', 'monospace', 'console'],
		icon: Terminal,
		swatch: { bg: 'oklch(0.145 0 0)', card: 'oklch(0.17 0 0)', accent: 'oklch(0.985 0 0)' }
	},
	{
		id: 'glass',
		labelKey: 'myaaw.settings.theme_glass',
		mode: 'dark',
		theme: 'glass',
		aliases: ['glass', 'kaca', 'frosted', 'blur'],
		icon: Sparkles,
		swatch: { bg: 'oklch(0.135 0 0)', card: 'oklch(0.19 0 0)', accent: 'oklch(0.985 0 0)' }
	},
	{
		id: 'system',
		labelKey: 'myaaw.settings.theme_system',
		mode: 'system',
		theme: '',
		aliases: ['system', 'sistem', 'auto'],
		icon: Monitor,
		swatch: {
			bg: 'linear-gradient(135deg, oklch(0.98 0 0) 50%, oklch(0.16 0 0) 50%)',
			card: 'oklch(0.55 0 0)',
			accent: 'oklch(0.5 0 0)'
		}
	}
];

/** The plain modes, shown apart from the named themes in Settings. */
export const MODES = APPEARANCE.filter((option) => option.theme === '');

/** The named themes. */
export const THEMES = APPEARANCE.filter((option) => option.theme !== '');

/**
 * The mode a named theme is designed for, or `undefined` for the plain modes.
 * Used to keep `data-theme` and the `dark` class from disagreeing.
 */
export function modeForTheme(theme: string | undefined): ThemeMode | undefined {
	return APPEARANCE.find((option) => option.theme !== '' && option.theme === theme)?.mode;
}

/** Whether an appearance option is the one currently in effect. */
export function isAppearanceActive(
	option: AppearanceOption,
	mode: ThemeMode,
	theme: string | undefined
): boolean {
	if (option.theme) return theme === option.theme;
	return theme === '' && mode === option.mode;
}

/**
 * Applies an appearance option. Plain modes clear `data-theme` first so a
 * surface that was translucent (glass) or restyled never lingers; named themes
 * set the theme and then the mode it is designed for.
 */
export function applyAppearance(option: AppearanceOption): void {
	setTheme(option.theme);
	if (option.mode === 'system') resetMode();
	else setMode(option.mode);
	queueSettingsPatch({ theme: option.theme, theme_mode: option.mode });
}

/**
 * Applies theme and mode loaded from controlplane.db without echoing back to
 * the server. Named themes enforce the mode they were designed for.
 */
export function applyRemoteAppearance(mode: string, themeId: string): void {
	// Older control planes can still return the previous house theme ID.
	const id = themeId === 'siamese' ? 'kremilu' : themeId;
	const named = THEMES.find((option) => option.theme === id);
	if (named) {
		setTheme(named.theme);
		if (named.mode === 'system') resetMode();
		else setMode(named.mode);
		return;
	}
	setTheme('');
	if (mode === 'light' || mode === 'dark') setMode(mode);
	else resetMode();
}

/** Whether the current custom theme paints frosted sheets (glass or mist). */
export function isFrosted(theme: string | undefined): boolean {
	return theme === 'glass' || theme === 'mist';
}
