export interface PendingImage {
	id: string;
	name: string;
	dataUrl: string;
	base64: string;
}

export interface PendingFile {
	id: string;
	name: string;
	mimeType: string;
	size: number;
	base64: string;
}

export const MAX_CHAT_IMAGES = 6;
export const MAX_CHAT_FILES = 8;

const MAX_IMAGE_BYTES = 10 * 1024 * 1024;
const MAX_IMAGE_EDGE = 1600;
const MAX_FILE_BYTES = 10 * 1024 * 1024;
const MAX_TOTAL_UPLOAD_BYTES = 20 * 1024 * 1024;

const IMAGE_TYPES = new Set(['image/png', 'image/jpeg', 'image/webp', 'image/gif']);
const FILE_EXTENSIONS = new Set([
	'.txt',
	'.md',
	'.markdown',
	'.csv',
	'.tsv',
	'.json',
	'.xml',
	'.yaml',
	'.yml',
	'.log',
	'.rtf',
	'.pdf',
	'.doc',
	'.docx',
	'.xls',
	'.xlsx',
	'.ppt',
	'.pptx',
	'.odt',
	'.ods',
	'.odp'
]);

function fileExtension(name: string): string {
	const dot = name.lastIndexOf('.');
	return dot >= 0 ? name.slice(dot).toLowerCase() : '';
}

export function isSupportedChatAttachment(file: File): boolean {
	return IMAGE_TYPES.has(file.type) || FILE_EXTENSIONS.has(fileExtension(file.name));
}

function readAsDataUrl(file: File): Promise<string> {
	return new Promise((resolve, reject) => {
		const reader = new FileReader();
		reader.onload = () => resolve(typeof reader.result === 'string' ? reader.result : '');
		reader.onerror = () => reject(reader.error ?? new Error('read failed'));
		reader.readAsDataURL(file);
	});
}

function readAsBase64(file: File): Promise<string> {
	return readAsDataUrl(file).then((dataUrl) =>
		dataUrl.includes(',') ? (dataUrl.split(',')[1] ?? '') : dataUrl
	);
}

function base64Bytes(value: string): number {
	return Math.ceil((value.length * 3) / 4);
}

function uploadBytes(images: PendingImage[], files: PendingFile[]): number {
	const imageBytes = images.reduce((sum, item) => sum + base64Bytes(item.base64), 0);
	const fileBytes = files.reduce((sum, item) => sum + item.size, 0);
	return imageBytes + fileBytes;
}

async function prepareImage(file: File): Promise<string> {
	const dataUrl = await readAsDataUrl(file);
	const image = new Image();
	await new Promise<void>((resolve, reject) => {
		image.onload = () => resolve();
		image.onerror = () => reject(new Error('decode failed'));
		image.src = dataUrl;
	});
	if (image.naturalWidth === 0 || image.naturalHeight === 0) {
		throw new Error('empty image');
	}
	const scale = Math.min(1, MAX_IMAGE_EDGE / Math.max(image.width, image.height));
	const canvas = document.createElement('canvas');
	canvas.width = Math.max(1, Math.round(image.width * scale));
	canvas.height = Math.max(1, Math.round(image.height * scale));
	const context = canvas.getContext('2d');
	if (!context) return dataUrl;
	context.fillStyle = '#ffffff';
	context.fillRect(0, 0, canvas.width, canvas.height);
	context.drawImage(image, 0, 0, canvas.width, canvas.height);
	return canvas.toDataURL('image/jpeg', 0.85);
}

export async function prepareChatAttachments(
	incoming: FileList | File[] | null | undefined,
	existingImages: PendingImage[],
	existingFiles: PendingFile[],
	onError: (key: string, params?: Record<string, string | number>) => void
): Promise<{ images: PendingImage[]; files: PendingFile[] }> {
	if (!incoming) return { images: [], files: [] };
	const candidates = Array.from(incoming);
	const images = candidates.filter((file) => IMAGE_TYPES.has(file.type));
	const documents = candidates.filter((file) => !IMAGE_TYPES.has(file.type));

	let totalBytes = uploadBytes(existingImages, existingFiles);

	const imageRoom = MAX_CHAT_IMAGES - existingImages.length;
	if (images.length > imageRoom) {
		onError('myaaw.chat.image_limit', { count: MAX_CHAT_IMAGES });
	}

	const addedImages: PendingImage[] = [];
	for (const file of images.slice(0, Math.max(0, imageRoom))) {
		if (file.size > MAX_IMAGE_BYTES) {
			onError('myaaw.chat.image_too_large', { size: 10 });
			continue;
		}
		try {
			const dataUrl = await prepareImage(file);
			const base64 = dataUrl.split(',')[1] ?? '';
			if (!base64) continue;
			const bytes = base64Bytes(base64);
			if (totalBytes + bytes > MAX_TOTAL_UPLOAD_BYTES) {
				onError('myaaw.chat.attachment_total_too_large', { size: 20 });
				continue;
			}
			addedImages.push({
				id: `${Date.now()}-${Math.random().toString(36).slice(2)}`,
				name: file.name,
				dataUrl,
				base64
			});
			totalBytes += bytes;
		} catch {
			onError('myaaw.chat.image_failed');
		}
	}

	const fileRoom = MAX_CHAT_FILES - existingFiles.length;
	if (documents.length > fileRoom) {
		onError('myaaw.chat.file_limit', { count: MAX_CHAT_FILES });
	}

	const addedFiles: PendingFile[] = [];
	for (const file of documents.slice(0, Math.max(0, fileRoom))) {
		const dot = file.name.lastIndexOf('.');
		const ext = dot >= 0 ? file.name.slice(dot).toLowerCase() : '';
		if (!FILE_EXTENSIONS.has(ext)) {
			onError('myaaw.chat.file_unsupported');
			continue;
		}
		if (file.size > MAX_FILE_BYTES) {
			onError('myaaw.chat.file_too_large', { size: 10 });
			continue;
		}
		if (totalBytes + file.size > MAX_TOTAL_UPLOAD_BYTES) {
			onError('myaaw.chat.attachment_total_too_large', { size: 20 });
			continue;
		}
		try {
			const base64 = await readAsBase64(file);
			if (!base64) continue;
			addedFiles.push({
				id: `${Date.now()}-${Math.random().toString(36).slice(2)}`,
				name: file.name,
				mimeType: file.type,
				size: file.size,
				base64
			});
			totalBytes += file.size;
		} catch {
			onError('myaaw.chat.file_failed');
		}
	}

	return { images: addedImages, files: addedFiles };
}
