import { afterEach, describe, expect, it, vi } from 'vitest';
import { attachToPostedDocument, pickFiles, postedDocumentRefusal } from './postedAttachments.js';

function answer(status: number, body: unknown): Response {
	return new Response(JSON.stringify(body), { status });
}

const document = { documentNo: 'R1', postingDate: '2026-10-15' };

afterEach(() => vi.unstubAllGlobals());

describe('postedDocumentRefusal', () => {
	it('asks the server with both values', async () => {
		const fetch = vi.fn().mockResolvedValue(answer(200, { success: true }));
		vi.stubGlobal('fetch', fetch);
		expect(await postedDocumentRefusal({ documentNo: 'A&B 1', postingDate: '2026-10-15' })).toBeNull();
		expect(fetch).toHaveBeenCalledWith('/api/attachments/posted-document?document_no=A%26B+1&posting_date=2026-10-15');
	});
	it("gives the server's message", async () => {
		vi.stubGlobal('fetch', vi.fn().mockResolvedValue(answer(400, { success: false, error: 'Nothing is posted' })));
		expect(await postedDocumentRefusal(document)).toBe('Nothing is posted');
	});
});

describe('pickFiles', () => {
	// the file dialog: the user picks these files, or cancels
	function dialog(files: File[] | null) {
		return vi.spyOn(HTMLInputElement.prototype, 'click').mockImplementation(function (this: HTMLInputElement) {
			expect(this.type).toBe('file');
			expect(this.multiple).toBe(true);
			if (files) Object.defineProperty(this, 'files', { value: files });
			this.dispatchEvent(new Event(files ? 'change' : 'cancel'));
		});
	}
	afterEach(() => vi.restoreAllMocks());
	it('gives every file picked, and none when the user cancels', async () => {
		const files = [new File(['a'], 'a.pdf'), new File(['b'], 'b.pdf')];
		dialog(files);
		expect(await pickFiles()).toEqual(files);
		dialog(null);
		expect(await pickFiles()).toEqual([]);
	});
});

describe('attachToPostedDocument', () => {
	it('uploads each file by itself and goes on after a refused one', async () => {
		const sent: string[][] = [];
		vi.stubGlobal(
			'fetch',
			vi.fn(async (_url: string, init: RequestInit) => {
				const form = init.body as FormData;
				const name = (form.get('file') as File).name;
				sent.push([String(form.get('document_no')), String(form.get('posting_date')), name]);
				if (name === 'twice.pdf') return answer(400, { success: false, error: 'The file twice.pdf is already attached.' });
				if (name === 'large.pdf') return answer(400, { success: false, error: 'The file is too large.' });
				if (name === 'lost.pdf') throw new TypeError('Failed to fetch');
				return answer(201, { success: true, data: {} });
			})
		);
		const files = ['a.pdf', 'twice.pdf', 'large.pdf', 'lost.pdf', 'b.pdf'].map((name) => new File(['x'], name));
		const refused: string[] = [];
		expect(await attachToPostedDocument(document, files, (message) => refused.push(message))).toBe(2);
		expect(sent).toEqual(files.map((f) => ['R1', '2026-10-15', f.name]));
		// every message names its file, once
		expect(refused).toEqual(['The file twice.pdf is already attached.', 'large.pdf: The file is too large.', 'lost.pdf: Failed to fetch']);
	});
});
