/**
 * A file uploaded to a running job for an input field of type "upload" (a large file, e.g. a
 * price file for the report proxy): announced to the job, then sent in pieces below the
 * server's request size limit. The field's value is the upload's ID; the routine reads the file
 * on the server.
 */

/** The size of a piece when the server names none */
export const DEFAULT_PIECE_SIZE = 4 * 1024 * 1024;

/** A size in bytes as people read it: 512 B, 1.5 KB, 40 MB */
export function formatBytes(bytes: number): string {
	if (bytes < 1024) return `${bytes} B`;
	const units = ['KB', 'MB', 'GB'];
	let value = bytes / 1024;
	let unit = 0;
	while (value >= 1024 && unit < units.length - 1) {
		value /= 1024;
		unit++;
	}
	return `${Number.isInteger(value) ? value : value.toFixed(1)} ${units[unit]}`;
}

/** The pieces a file of size bytes is sent in: [start, end) */
export function uploadPieces(size: number, pieceSize: number): [number, number][] {
	const pieces: [number, number][] = [];
	const step = pieceSize > 0 ? pieceSize : DEFAULT_PIECE_SIZE;
	for (let start = 0; start < size; start += step) pieces.push([start, Math.min(size, start + step)]);
	return pieces;
}

/** The error text of a refused request */
async function refusal(res: Response): Promise<string> {
	try {
		return (await res.json()).error || res.statusText;
	} catch {
		return res.statusText;
	}
}

/**
 * Uploads a file to a job for an upload field; onProgress gets the bytes sent so far. Resolves
 * to the upload's ID (the field's value); rejects with the reason when the server refuses.
 */
export async function uploadToJob(
	jobId: string,
	field: string,
	file: File,
	onProgress?: (sent: number) => void
): Promise<string> {
	const base = `/api/jobs/${encodeURIComponent(jobId)}/uploads`;
	const start = await fetch(base, {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ field, name: file.name, size: file.size })
	});
	if (!start.ok) throw new Error(await refusal(start));
	const { upload_id: uploadId, piece_size: pieceSize } = (await start.json()).data as { upload_id: string; piece_size: number };

	onProgress?.(0);
	for (const [from, to] of uploadPieces(file.size, pieceSize)) {
		const res = await fetch(`${base}/${encodeURIComponent(uploadId)}?offset=${from}`, {
			method: 'PUT',
			headers: { 'Content-Type': 'application/octet-stream' },
			body: file.slice(from, to)
		});
		if (!res.ok) throw new Error(await refusal(res));
		onProgress?.(to);
	}
	return uploadId;
}
