import { describe, it, expect } from 'vitest';
import { fileActionPath, dispositionFileName } from './fileAction.js';

describe('fileActionPath', () => {
	it('fills the row values in', () => {
		expect(fileActionPath('/api/attachments/{entry_no}/download', { entry_no: 12 })).toBe('/api/attachments/12/download');
		expect(fileActionPath('/api/x/{code}', { code: 'A B/C' })).toBe('/api/x/A%20B%2FC');
	});
	it('refuses paths outside /api/ and blank values', () => {
		expect(fileActionPath('https://example.com/{entry_no}', { entry_no: 1 })).toBeNull();
		expect(fileActionPath('/api/../x', {})).toBeNull();
		expect(fileActionPath('//example.com/api/x', {})).toBeNull();
		expect(fileActionPath('/api/attachments/{entry_no}/download', { entry_no: '' })).toBeNull();
		expect(fileActionPath('/api/attachments/{entry_no}/download', null)).toBeNull();
	});
});

describe('dispositionFileName', () => {
	it('reads the UTF-8 name first', () => {
		expect(dispositionFileName(`attachment; filename="Faktura _ mai.pdf"; filename*=UTF-8''Faktura%20%E2%80%93%20mai.pdf`)).toBe('Faktura – mai.pdf');
		expect(dispositionFileName('inline; filename="a.pdf"')).toBe('a.pdf');
		expect(dispositionFileName(null, 'x')).toBe('x');
	});
});
