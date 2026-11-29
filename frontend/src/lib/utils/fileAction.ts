// Files from the server for a page action (file_url) or a card's attachments: the path is
// built from the row's fields and must stay under /api/; the file is saved (download) or shown
// over the page (preview: PDF and pictures only — the server refuses other types).
import { downloadBlob, showPreview } from './printout.js';
import { toast } from '#lib/stores/toast.js';

/** The action's path with {field} replaced by the row's values (null: not a path under /api/, or a field is blank) */
export function fileActionPath(template: string, record: Record<string, unknown> | null | undefined): string | null {
	if (!template.startsWith('/api/') || template.includes('..') || template.includes('//')) return null;
	let missing = false;
	const path = template.replace(/\{([a-z0-9_]+)\}/g, (_, field: string) => {
		const value = record?.[field];
		if (value === undefined || value === null || value === '') {
			missing = true;
			return '';
		}
		return encodeURIComponent(String(value));
	});
	return missing ? null : path;
}

/** The file name of a Content-Disposition header (filename*, else filename) */
export function dispositionFileName(header: string | null, fallback = 'file'): string {
	if (!header) return fallback;
	const star = /filename\*=UTF-8''([^;]+)/i.exec(header);
	if (star) {
		try {
			return decodeURIComponent(star[1].trim());
		} catch {
			// a broken encoding: the plain name below
		}
	}
	const plain = /filename="([^"]*)"/i.exec(header);
	return plain?.[1] || fallback;
}

/** Gets the file and saves it, or shows it over the page; errors become a toast */
export async function openFile(path: string, preview: boolean): Promise<void> {
	const response = await fetch(path);
	if (!response.ok) {
		const result = await response.json().catch(() => ({}));
		toast.error(result.error ?? response.statusText);
		return;
	}
	const type = response.headers.get('Content-Type') ?? 'application/octet-stream';
	const blob = new Blob([await response.arrayBuffer()], { type });
	const filename = dispositionFileName(response.headers.get('Content-Disposition'));
	if (preview) {
		showPreview({ url: URL.createObjectURL(blob), blob, filename, file: true });
	} else {
		downloadBlob(blob, filename);
	}
}
