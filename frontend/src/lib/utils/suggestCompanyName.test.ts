import { describe, it, expect } from 'vitest';
import { suggestCompanyName } from './company.js';

describe('suggestCompanyName', () => {
	it('spells Æ, Ø and Å with a-z', () => {
		expect(suggestCompanyName('GAMMA Å')).toBe('gamma_aa');
		expect(suggestCompanyName('Blåbær Økonomi AS')).toBe('blaabaer_oekonomi_as');
	});

	it('drops accents and joins other characters with one underscore', () => {
		expect(suggestCompanyName('Café Müller & Co.')).toBe('cafe_muller_co');
		expect(suggestCompanyName('  North -- South  ')).toBe('north_--_south');
		expect(suggestCompanyName('Demo Company 01')).toBe('demo_company_01');
	});

	it('cuts the name to 50 characters without a trailing separator', () => {
		const name = suggestCompanyName('a'.repeat(49) + ' b' + 'c'.repeat(10));
		expect(name).toBe('a'.repeat(49));
		expect(suggestCompanyName('x'.repeat(80))).toHaveLength(50);
	});

	it('gives nothing for a display name without letters or digits', () => {
		expect(suggestCompanyName('')).toBe('');
		expect(suggestCompanyName('— & —')).toBe('');
	});
});
