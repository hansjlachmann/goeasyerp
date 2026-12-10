import { describe, it, expect } from 'vitest';
import { fillerRowCount } from '../fillerRows';

describe('fillerRowCount', () => {
	it('fills the room with whole rows', () => {
		expect(fillerRowCount(300, 30)).toBe(9); // 2 px kept free: 298 / 30
		expect(fillerRowCount(302, 30)).toBe(10);
		expect(fillerRowCount(320, 30)).toBe(10);
	});

	it('gives none when there is no room or no row height', () => {
		expect(fillerRowCount(0, 30)).toBe(0);
		expect(fillerRowCount(-120, 30)).toBe(0); // the lines fill the subpage: it scrolls
		expect(fillerRowCount(20, 30)).toBe(0);
		expect(fillerRowCount(300, 0)).toBe(0);
		expect(fillerRowCount(Number.NaN, 30)).toBe(0);
	});
});
