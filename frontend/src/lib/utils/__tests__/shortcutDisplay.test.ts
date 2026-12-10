import { describe, it, expect } from 'vitest';
import { formatShortcut, platformShortcutStyle, setShortcutKeys, shortcutStyle, shortcutStyleFor } from '../shortcutDisplay.svelte';

const nav = (platform: string, uaPlatform?: string) =>
	({ platform, userAgentData: uaPlatform === undefined ? undefined : { platform: uaPlatform } }) as unknown as Navigator;

describe('shortcut display', () => {
	it('takes the style from the platform when automatic', () => {
		expect(platformShortcutStyle(nav('MacIntel'))).toBe('macos');
		expect(platformShortcutStyle(nav('', 'macOS'))).toBe('macos');
		expect(platformShortcutStyle(nav('iPad'))).toBe('macos');
		expect(platformShortcutStyle(nav('Win32', 'Windows'))).toBe('standard');
		expect(platformShortcutStyle(nav('Linux x86_64'))).toBe('standard');
		expect(platformShortcutStyle(undefined)).toBe('standard');
		expect(shortcutStyleFor('', nav('MacIntel'))).toBe('macos');
		expect(shortcutStyleFor(undefined, nav('Win32'))).toBe('standard');
	});

	it('a fixed setting wins over the platform', () => {
		expect(shortcutStyleFor('standard', nav('MacIntel'))).toBe('standard');
		expect(shortcutStyleFor('macos', nav('Win32'))).toBe('macos');
	});

	it('formats with the setting in use', () => {
		setShortcutKeys('macos');
		expect(shortcutStyle()).toBe('macos');
		expect(formatShortcut('Ctrl+P')).toBe('⌘P');
		setShortcutKeys('standard');
		expect(formatShortcut('Ctrl+P')).toBe('Ctrl+P');
	});
});
