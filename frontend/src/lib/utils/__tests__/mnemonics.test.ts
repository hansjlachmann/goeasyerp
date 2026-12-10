import { describe, it, expect } from 'vitest';
import { assignMnemonics, takenMenuLetters, menuShortcut, splitCaption } from '../mnemonics';

describe('assignMnemonics', () => {
	it('takes the first letter of a word that is free', () => {
		const [posting, functions, line] = assignMnemonics(['Posting', 'Functions', 'Line']);
		expect(posting).toEqual({ letter: 'P', index: 0 });
		expect(functions).toEqual({ letter: 'F', index: 0 });
		expect(line).toEqual({ letter: 'L', index: 0 });
	});

	it('goes to the next word, then any letter, when the first is taken', () => {
		const m = assignMnemonics(['Posting', 'Print Setup', 'Pp']);
		expect(m[1]).toEqual({ letter: 'S', index: 6 });
		expect(m[2]).toBeNull(); // only P, taken
	});

	it('leaves out letters an action uses and characters the keys do not report', () => {
		const [m] = assignMnemonics(['Ørder'], ['R']);
		expect(m).toEqual({ letter: 'D', index: 2 });
	});
});

describe('helpers', () => {
	it('finds the Alt+Shift letters of the actions', () => {
		expect([...takenMenuLetters(['Alt+Shift+T', 'Alt+M', 'F7', undefined, 'Alt+Shift+L'])].sort()).toEqual(['L', 'T']);
	});
	it('makes the key and splits the caption', () => {
		expect(menuShortcut({ letter: 'P', index: 0 })).toBe('Alt+Shift+P');
		expect(splitCaption('Functions', { letter: 'U', index: 1 })).toEqual(['F', 'u', 'nctions']);
		expect(splitCaption('Line', null)).toEqual(['Line', '', '']);
	});
});
