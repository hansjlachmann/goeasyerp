// Export of a list to Excel or CSV (the list's Export menu, Alt+Shift+X): what the list sends to
// POST /api/tables/:table/export — the columns as the list shows them (its visible columns in
// the user's order, with their captions and widths) and which records (the selected ones, or the
// whole list's query) — and the file name the server's answer gives.

export type ExportFormat = 'xlsx' | 'csv';

export interface ExportColumn {
	field: string;
	caption: string;
	width: number;
}

export interface ExportRequest {
	format: ExportFormat;
	columns: ExportColumn[];
	file_name: string;
	keys?: string[];
	all?: boolean;
}

// The records to export: with several rows selected those (Ctrl+A: all of the list), else the
// whole list as filtered
export function exportSelection(selection: { all: boolean; keys: Iterable<string> }, multiSelected: boolean): { keys?: string[]; all?: boolean } {
	if (selection.all || !multiSelected) return { all: true };
	return { keys: [...selection.keys] };
}

// The file name of a download's Content-Disposition (filename*=UTF-8''…, else filename="…")
export function fileNameOf(disposition: string | null, fallback: string): string {
	if (!disposition) return fallback;
	const star = /filename\*=UTF-8''([^;]+)/i.exec(disposition);
	if (star) {
		try {
			return decodeURIComponent(star[1].trim());
		} catch {
			// a malformed name: the plain one below
		}
	}
	const plain = /filename="?([^";]+)"?/i.exec(disposition);
	return plain ? plain[1].trim() : fallback;
}
