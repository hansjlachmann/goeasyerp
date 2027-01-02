// Files attached to a posted document from Navigate (Add Attachment), by its document no. and
// posting date: the server finds the Posted Document, or makes it with the first file.

export interface PostedDocumentRef {
	documentNo: string;
	postingDate: string; // ISO
}

/** Why the server does not take files for the document, or null when it does */
export async function postedDocumentRefusal(postedDoc: PostedDocumentRef): Promise<string | null> {
	const params = new URLSearchParams({ document_no: postedDoc.documentNo, posting_date: postedDoc.postingDate });
	return refusalOf(fetch(`/api/attachments/posted-document?${params}`));
}

/** Opens the browser's file dialog, for several files; none when the user cancels */
export function pickFiles(): Promise<File[]> {
	return new Promise((resolve) => {
		const input = document.createElement('input');
		input.type = 'file';
		input.multiple = true;
		input.addEventListener('change', () => resolve(Array.from(input.files ?? [])));
		input.addEventListener('cancel', () => resolve([]));
		input.click();
	});
}

/** Attaches the files one by one; a refused one is reported with its name and does not stop the others. Returns how many were attached. */
export async function attachToPostedDocument(postedDoc: PostedDocumentRef, files: File[], onrefused: (message: string) => void): Promise<number> {
	let attached = 0;
	for (const file of files) {
		const form = new FormData();
		form.append('document_no', postedDoc.documentNo);
		form.append('posting_date', postedDoc.postingDate);
		form.append('file', file, file.name);
		const refusal = await refusalOf(fetch('/api/attachments', { method: 'POST', body: form }));
		if (refusal === null) attached++;
		else onrefused(refusal.includes(file.name) ? refusal : `${file.name}: ${refusal}`);
	}
	return attached;
}

/** The message of a request that failed or was refused, null when it went well */
async function refusalOf(request: Promise<Response>): Promise<string | null> {
	try {
		const response = await request;
		const result = await response.json().catch(() => ({}));
		if (response.ok && result.success !== false) return null;
		return result.error ?? (response.statusText || String(response.status));
	} catch (err) {
		return err instanceof Error ? err.message : String(err);
	}
}
