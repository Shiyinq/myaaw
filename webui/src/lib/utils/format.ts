import { formatDate, formatTime } from '$lib/i18n';

/** Bytes as a short human string, matching the file browsers. */
export function formatSize(size: number): string {
	if (size < 1024) return `${size} B`;
	if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KiB`;
	return `${(size / (1024 * 1024)).toFixed(1)} MiB`;
}

/** A compact date for list metadata: "3 Nov". */
export function formatShortDate(value: string | undefined): string {
	if (!value) return '';
	return formatDate(value, { day: 'numeric', month: 'short' });
}

/** Compact date + 24h time for cards and metadata: "3 Dec, 00:45" (includes year if not current year). */
export function formatShortDateTime(value: string | undefined): string {
	if (!value) return '';
	const d = new Date(value);
	if (isNaN(d.getTime())) return value;
	const sameYear = d.getFullYear() === new Date().getFullYear();
	const datePart = formatDate(
		d,
		sameYear
			? { day: 'numeric', month: 'short' }
			: { day: 'numeric', month: 'short', year: 'numeric' }
	);
	const timePart = formatTime(d, { hour: '2-digit', minute: '2-digit', hour12: false });
	return `${datePart}, ${timePart}`;
}

/** Full date + 24h time with seconds for audit timelines and tooltips: "3 Dec 2026, 00:45:12". */
export function formatFullDateTime(value: string | undefined): string {
	if (!value) return '';
	const d = new Date(value);
	if (isNaN(d.getTime())) return value;
	const datePart = formatDate(d, { day: 'numeric', month: 'short', year: 'numeric' });
	const timePart = formatTime(d, {
		hour: '2-digit',
		minute: '2-digit',
		second: '2-digit',
		hour12: false
	});
	return `${datePart}, ${timePart}`;
}
