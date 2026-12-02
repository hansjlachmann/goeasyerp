import { afterEach, describe, expect, it, vi } from 'vitest';
import { formatBytes, uploadPieces, uploadToJob } from './fileUpload.js';

describe('formatBytes', () => {
	it('shows sizes as people read them', () => {
		expect(formatBytes(512)).toBe('512 B');
		expect(formatBytes(1536)).toBe('1.5 KB');
		expect(formatBytes(40 * 1024 * 1024)).toBe('40 MB');
	});
});

describe('uploadPieces', () => {
	it('cuts a file into pieces of the size the server names', () => {
		expect(uploadPieces(10, 4)).toEqual([[0, 4], [4, 8], [8, 10]]);
		expect(uploadPieces(8, 4)).toEqual([[0, 4], [4, 8]]);
		expect(uploadPieces(0, 4)).toEqual([]);
	});
});

describe('uploadToJob', () => {
	afterEach(() => vi.unstubAllGlobals());

	it('announces the file, then sends its pieces in order', async () => {
		const calls: { url: string; method: string; size?: number }[] = [];
		vi.stubGlobal('fetch', vi.fn(async (url: string, init: RequestInit) => {
			calls.push({ url, method: init.method ?? 'GET', size: init.body instanceof Blob ? init.body.size : undefined });
			const data = init.method === 'POST' ? { upload_id: 'U1', piece_size: 4 } : { received: 0 };
			return new Response(JSON.stringify({ success: true, data }), { status: 200 });
		}));
		const sent: number[] = [];
		const id = await uploadToJob('J1', 'file', new File(['abcdefghij'], 'prices.csv'), (n) => sent.push(n));
		expect(id).toBe('U1');
		expect(calls.map((c) => `${c.method} ${c.url} ${c.size ?? ''}`)).toEqual([
			'POST /api/jobs/J1/uploads ',
			'PUT /api/jobs/J1/uploads/U1?offset=0 4',
			'PUT /api/jobs/J1/uploads/U1?offset=4 4',
			'PUT /api/jobs/J1/uploads/U1?offset=8 2'
		]);
		expect(sent).toEqual([0, 4, 8, 10]);
	});

	it('rejects with the reason the server gives', async () => {
		vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify({ success: false, error: 'the file is larger than allowed' }), { status: 413 })));
		await expect(uploadToJob('J1', 'file', new File(['x'], 'p.csv'))).rejects.toThrow('the file is larger than allowed');
	});
});
