// Underlined letters of menus (classic menu buttons): Alt+Shift+<letter> opens a page's menu
// button (Posting, Functions …), and in an open menu the item's letter runs it. The letters
// come from the captions in the user's language: the first letter of a word that is free, else
// any free letter of the caption (A–Z only, as the keys report them). Keys an action already
// uses (an action's Alt+Shift+L) are never a menu's letter.

export interface Mnemonic {
	letter: string; // A–Z
	index: number; // its position in the caption (underlined)
}

function candidates(caption: string): Array<{ letter: string; index: number }> {
	const out: Array<{ letter: string; index: number }> = [];
	const chars = Array.from(caption);
	const isLetter = (c: string) => /^[A-Za-z]$/.test(c);
	// word starts first, then the other letters
	chars.forEach((c, i) => {
		if (isLetter(c) && (i === 0 || !/\p{L}/u.test(chars[i - 1]))) out.push({ letter: c.toUpperCase(), index: i });
	});
	chars.forEach((c, i) => {
		if (isLetter(c)) out.push({ letter: c.toUpperCase(), index: i });
	});
	return out;
}

// One letter per caption, none twice and none of `taken`; null when no letter is left
export function assignMnemonics(captions: string[], taken: Iterable<string> = []): (Mnemonic | null)[] {
	const used = new Set(Array.from(taken, (l) => l.toUpperCase()));
	return captions.map((caption) => {
		const pick = candidates(caption ?? '').find((c) => !used.has(c.letter));
		if (!pick) return null;
		used.add(pick.letter);
		return pick;
	});
}

// The letters of the page's Alt+Shift+<letter> action shortcuts (a menu must not take them)
export function takenMenuLetters(shortcuts: Array<string | undefined>): Set<string> {
	const out = new Set<string>();
	for (const s of shortcuts) {
		const m = /^Alt\+Shift\+([A-Z])$/.exec(s ?? '');
		if (m) out.add(m[1]);
	}
	return out;
}

// The key that opens a menu button with this letter
export function menuShortcut(m: Mnemonic): string {
	return `Alt+Shift+${m.letter}`;
}

// The caption split around the underlined letter
export function splitCaption(caption: string, m: Mnemonic | null | undefined): [string, string, string] {
	const chars = Array.from(caption ?? '');
	if (!m || m.index < 0 || m.index >= chars.length) return [caption ?? '', '', ''];
	return [chars.slice(0, m.index).join(''), chars[m.index], chars.slice(m.index + 1).join('')];
}
