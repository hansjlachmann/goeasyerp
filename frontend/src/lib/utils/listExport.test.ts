import { describe, expect, it } from 'vitest';
import { exportSelection, fileNameOf } from './listExport.js';

describe('exportSelection', () => {
	it('exports the whole list without a multi-selection', () => {
		expect(exportSelection({ all: false, keys: ['C01'] }, false)).toEqual({ all: true });
	});
	it('exports the selected rows', () => {
		expect(exportSelection({ all: false, keys: new Set(['C01', 'C02']) }, true)).toEqual({ keys: ['C01', 'C02'] });
	});
	it('exports all with Ctrl+A', () => {
		expect(exportSelection({ all: true, keys: [] }, true)).toEqual({ all: true });
	});
});

describe('fileNameOf', () => {
	it('reads the UTF-8 name', () => {
		expect(fileNameOf(`attachment; filename="Kunde_liste.xlsx"; filename*=UTF-8''Kundeliste%20%C3%A6%C3%B8%C3%A5.xlsx`, 'x')).toBe('Kundeliste æøå.xlsx');
	});
	it('reads the plain name', () => {
		expect(fileNameOf('attachment; filename="Customer List 2026-12-10.csv"', 'x')).toBe('Customer List 2026-12-10.csv');
	});
	it('falls back', () => {
		expect(fileNameOf(null, 'export.csv')).toBe('export.csv');
	});
});
