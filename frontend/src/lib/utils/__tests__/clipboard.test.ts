import { describe, it, expect } from 'vitest';
import { rowsToTsv, spreadsheetSafe, tsvField } from '../clipboard';

describe('spreadsheetSafe', () => {
	it('leaves plain text and an empty value as they are', () => {
		expect(spreadsheetSafe('Customer 10000')).toBe('Customer 10000');
		expect(spreadsheetSafe('a = b')).toBe('a = b');
		expect(spreadsheetSafe('mail@example.com')).toBe('mail@example.com');
		expect(spreadsheetSafe('')).toBe('');
	});

	it('marks a value starting with a formula character as text', () => {
		expect(spreadsheetSafe('=HYPERLINK("http://x","y")')).toBe(`'=HYPERLINK("http://x","y")`);
		expect(spreadsheetSafe('+cmd')).toBe(`'+cmd`);
		expect(spreadsheetSafe('-cmd')).toBe(`'-cmd`);
		expect(spreadsheetSafe('@SUM(A1:A2)')).toBe(`'@SUM(A1:A2)`);
	});

	it('marks a value starting with a tab or carriage return as text', () => {
		expect(spreadsheetSafe('\t=1+1')).toBe(`'\t=1+1`);
		expect(spreadsheetSafe('\r=1+1')).toBe(`'\r=1+1`);
	});

	it('leaves numbers with a sign as they are', () => {
		expect(spreadsheetSafe('-1234.50')).toBe('-1234.50');
		expect(spreadsheetSafe('+5')).toBe('+5');
		expect(spreadsheetSafe('-1 234,56')).toBe('-1 234,56');
		expect(spreadsheetSafe('-1.234,56')).toBe('-1.234,56');
		expect(spreadsheetSafe("-1'234.56")).toBe("-1'234.56");
		expect(spreadsheetSafe('-1\u00a0234,56')).toBe('-1\u00a0234,56');
		expect(spreadsheetSafe('-1\u202f234,56')).toBe('-1\u202f234,56');
		expect(spreadsheetSafe('-12 %')).toBe('-12 %');
		expect(spreadsheetSafe('-12%')).toBe('-12%');
	});

	it('marks a signed value that is not only a number as text', () => {
		expect(spreadsheetSafe('-')).toBe(`'-`);
		expect(spreadsheetSafe('-2+3')).toBe(`'-2+3`);
		expect(spreadsheetSafe('+1 (555) 0100')).toBe(`'+1 (555) 0100`);
	});
});

describe('tsvField', () => {
	it('leaves a plain value as it is', () => {
		expect(tsvField('Name')).toBe('Name');
		expect(tsvField('-1 234,56')).toBe('-1 234,56');
		expect(tsvField('')).toBe('');
	});

	it('turns tabs and line breaks inside a value into a space', () => {
		expect(tsvField('a\tb')).toBe('a b');
		expect(tsvField('line 1\nline 2')).toBe('line 1 line 2');
		expect(tsvField('line 1\r\nline 2')).toBe('line 1 line 2');
		expect(tsvField('a\t\t\nb')).toBe('a b');
	});

	it('marks formulas as text and keeps them in one cell', () => {
		expect(tsvField('=1+1')).toBe(`'=1+1`);
		expect(tsvField('\t=1+1')).toBe(`' =1+1`);
		expect(tsvField('=A1\n+B1')).toBe(`'=A1 +B1`);
	});
});

describe('rowsToTsv', () => {
	it('gives the captions line and one tab-separated line per row', () => {
		const tsv = rowsToTsv(
			['No.', 'Name', 'Balance'],
			[
				['10000', 'Contoso', '-1 234,56'],
				['20000', '=HYPERLINK("x")', ''],
				['30000', 'two\nlines', '+5']
			]
		);
		expect(tsv).toBe(
			['No.\tName\tBalance', '10000\tContoso\t-1 234,56', `20000\t'=HYPERLINK("x")\t`, '30000\ttwo lines\t+5'].join('\n')
		);
	});

	it('gives only the captions line when there are no rows', () => {
		expect(rowsToTsv(['No.', 'Name'], [])).toBe('No.\tName');
	});

	it('makes captions spreadsheet-safe too', () => {
		expect(rowsToTsv(['=x', 'a\tb'], [['1', '2']])).toBe(`'=x\ta b\n1\t2`);
	});
});
