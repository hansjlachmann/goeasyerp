// Blank rows below a subpage's lines (classic look): the grid goes on down to the bottom of
// the subpage with empty rows of cells. Display only — they are not records.

// A little room kept free, so the borders never make the list scroll
const SLACK_PX = 2;

// How many blank rows fit into the room left below the last row: whole rows only
export function fillerRowCount(roomBelowPx: number, rowHeightPx: number): number {
	if (!(rowHeightPx > 0) || !(roomBelowPx > SLACK_PX)) return 0;
	return Math.max(0, Math.floor((roomBelowPx - SLACK_PX) / rowHeightPx));
}

// The room below the last real row (or the column header) inside the visible part of the list
// container; the blank rows themselves are left out, so drawing them does not change it
export function roomBelowRows(container: HTMLElement): { room: number; rowHeight: number } {
	const table = container.querySelector('table');
	if (!table) return { room: 0, rowHeight: 0 };
	const all = Array.from(table.querySelectorAll<HTMLTableRowElement>('tr'));
	const rows = all.filter((row) => !row.classList.contains('filler-row'));
	const last = rows[rows.length - 1];
	if (!last) return { room: 0, rowHeight: 0 };
	// the height of a line — with no lines, of a blank row; with neither yet, the column header's
	// (often higher: the count is measured again once the first blank rows are drawn)
	const bodyRow = all.find((row) => row.parentElement?.tagName === 'TBODY');
	const rowHeight = (bodyRow ?? last).getBoundingClientRect().height;
	const box = container.getBoundingClientRect();
	const bottom = box.top + container.clientTop + container.clientHeight;
	return { room: bottom - last.getBoundingClientRect().bottom, rowHeight };
}
