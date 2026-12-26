import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
	clearPageCustomizations,
	loadColumnWidths,
	loadPageCustomizations,
	loadRowNumbersPreference,
	saveColumnWidths,
	savePageCustomizations,
	saveRowNumbersPreference
} from '../customizationStorage';

const { savePreference } = vi.hoisted(() => ({
	savePreference: vi.fn(() => Promise.resolve())
}));

vi.mock('$app/env', () => ({ browser: true }));
vi.mock('#lib/services/api.js', () => ({ api: { savePreference } }));

interface Layout {
	customizations: Record<string, { visible: boolean; order?: number }>;
	widths: Record<string, number>;
	row_numbers: boolean;
}

const USER_A = 'user-a';
const USER_B = 'user-b';

const DEFAULTS: Layout = { customizations: {}, widths: {}, row_numbers: false };
const LAYOUT_X: Layout = {
	customizations: { city: { visible: false, order: 2 } },
	widths: { name: 180 },
	row_numbers: true
};
const LAYOUT_Y: Layout = {
	customizations: { name: { visible: true, order: 1 } },
	widths: { city: 96 },
	row_numbers: false
};
const LAYOUT_Z: Layout = {
	customizations: { no: { visible: false } },
	widths: { no: 72 },
	row_numbers: false
};

function readLayout(userId: string, pageId: number) {
	return {
		customizations: loadPageCustomizations(userId, pageId),
		widths: loadColumnWidths(userId, pageId),
		row_numbers: loadRowNumbersPreference(userId, pageId)
	};
}

function saveLayout(userId: string, pageId: number, layout: Layout): void {
	savePageCustomizations(userId, pageId, layout.customizations);
	saveColumnWidths(userId, pageId, layout.widths);
	saveRowNumbersPreference(userId, pageId, layout.row_numbers);
}

describe('customizationStorage', () => {
	beforeEach(() => {
		vi.useFakeTimers();
		localStorage.clear();
		savePreference.mockClear();
	});

	afterEach(() => {
		vi.runOnlyPendingTimers();
		vi.useRealTimers();
		savePreference.mockClear();
		localStorage.clear();
	});

	it('returns defaults without uploading when nothing is saved', () => {
		expect(readLayout(USER_A, 21)).toStrictEqual(DEFAULTS);

		vi.advanceTimersByTime(500);
		expect(savePreference.mock.calls).toStrictEqual([]);
	});

	it('isolates layouts by user and page', () => {
		saveLayout(USER_A, 21, LAYOUT_X);
		expect(readLayout(USER_A, 21)).toStrictEqual(LAYOUT_X);
		expect(readLayout(USER_B, 21)).toStrictEqual(DEFAULTS);
		expect(readLayout(USER_A, 22)).toStrictEqual(DEFAULTS);

		saveLayout(USER_B, 21, LAYOUT_Y);
		saveLayout(USER_A, 22, LAYOUT_Z);
		expect(readLayout(USER_A, 21)).toStrictEqual(LAYOUT_X);
		expect(readLayout(USER_B, 21)).toStrictEqual(LAYOUT_Y);
		expect(readLayout(USER_A, 22)).toStrictEqual(LAYOUT_Z);
		expect(readLayout(USER_B, 22)).toStrictEqual(DEFAULTS);

		saveRowNumbersPreference(USER_A, 21, false);
		expect(readLayout(USER_A, 21)).toStrictEqual({
			customizations: { city: { visible: false, order: 2 } },
			widths: { name: 180 },
			row_numbers: false
		});
	});

	it('clears only the customizations of the given user and page', () => {
		saveLayout(USER_A, 21, LAYOUT_X);
		saveLayout(USER_B, 21, LAYOUT_Y);
		saveLayout(USER_A, 22, LAYOUT_Z);
		vi.advanceTimersByTime(500);
		savePreference.mockClear();

		clearPageCustomizations(USER_A, 21);
		expect(readLayout(USER_A, 21)).toStrictEqual({
			customizations: {},
			widths: { name: 180 },
			row_numbers: true
		});
		expect(readLayout(USER_B, 21)).toStrictEqual(LAYOUT_Y);
		expect(readLayout(USER_A, 22)).toStrictEqual(LAYOUT_Z);

		vi.advanceTimersByTime(500);
		expect(savePreference.mock.calls).toStrictEqual([
			[
				21,
				'LAYOUT',
				'DEFAULT',
				{ customizations: {}, widths: { name: 180 }, row_numbers: true },
				false
			]
		]);
	});

	it.each([
		{
			field: 'customizations',
			save: () => savePageCustomizations(USER_A, '21', { city: { visible: false, order: 2 } }),
			expected: {
				customizations: { city: { visible: false, order: 2 } },
				widths: {},
				row_numbers: false
			}
		},
		{
			field: 'widths',
			save: () => saveColumnWidths(USER_A, 21, { name: 180 }),
			expected: { customizations: {}, widths: { name: 180 }, row_numbers: false }
		},
		{
			field: 'row_numbers',
			save: () => saveRowNumbersPreference(USER_A, 21, true),
			expected: { customizations: {}, widths: {}, row_numbers: true }
		}
	])('uploads once, 500ms after saving only $field', ({ save, expected }) => {
		const expectedCalls = [[21, 'LAYOUT', 'DEFAULT', expected, false]];

		save();
		expect(readLayout(USER_A, 21)).toStrictEqual(expected);

		vi.advanceTimersByTime(499);
		expect(savePreference.mock.calls).toStrictEqual([]);

		vi.advanceTimersByTime(1);
		expect(savePreference.mock.calls).toStrictEqual(expectedCalls);

		vi.advanceTimersByTime(500);
		expect(savePreference.mock.calls).toStrictEqual(expectedCalls);
	});

	it('stores page zero locally without uploading it', () => {
		saveRowNumbersPreference(USER_A, 0, true);
		expect(readLayout(USER_A, 0)).toStrictEqual({
			customizations: {},
			widths: {},
			row_numbers: true
		});

		vi.advanceTimersByTime(500);
		expect(savePreference.mock.calls).toStrictEqual([]);
	});
});
