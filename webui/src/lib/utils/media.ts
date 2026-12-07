/**
 * Formats a video URL for reliable first-frame preview on macOS WKWebView and
 * Safari. Returns `undefined` while a signed URL is still pending (`data:,`)
 * so `<video>` does not enter an error state before the signed URL arrives, and
 * appends `#t=0.001` so WebKit decodes and paints the initial frame instead of
 * rendering a solid black rectangle before playback.
 */
export function videoPreviewSrc(src: string | undefined | null): string | undefined {
	if (!src || src === 'data:,') return undefined;
	if (src.startsWith('data:') || src.includes('#')) return src;
	return `${src}#t=0.001`;
}
