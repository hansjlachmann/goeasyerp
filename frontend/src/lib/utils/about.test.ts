import { describe, it, expect } from 'vitest';
import { supportMailto, displayUrl } from './about';

describe('about', () => {
	it('builds the support e-mail link with an encoded subject', () => {
		expect(supportMailto('contact@goeasyerp.org', 'GoEasyERP 0.1.207 – support')).toBe(
			'mailto:contact@goeasyerp.org?subject=GoEasyERP%200.1.207%20%E2%80%93%20support'
		);
	});

	it('shows the website without its scheme', () => {
		expect(displayUrl('https://goeasyerp.org')).toBe('goeasyerp.org');
		expect(displayUrl('https://goeasyerp.org/')).toBe('goeasyerp.org');
	});
});
