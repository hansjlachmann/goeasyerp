import { describe, it, expect } from 'vitest';
import { formatFileSize } from './fileSize.js';

describe('formatFileSize', () => {
	it('shows bytes, kB and MB', () => {
		expect(formatFileSize(512)).toBe('512 B');
		expect(formatFileSize(1500)).toBe('1.5 kB');
		expect(formatFileSize(245_000)).toBe('245 kB');
		expect(formatFileSize(7_000_000)).toBe('7.0 MB');
		expect(formatFileSize(1500, 'nb-NO')).toBe('1,5 kB');
		expect(formatFileSize(-1)).toBe('');
	});
});
