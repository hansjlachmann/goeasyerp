import { describe, it, expect } from 'vitest';
import { getShortcutKey, commonShortcuts, shortcuts, formatShortcutAs } from '../shortcuts';

function key(init: Partial<KeyboardEvent>): KeyboardEvent {
	return { ctrlKey: false, metaKey: false, altKey: false, shiftKey: false, code: '', key: '', ...init } as KeyboardEvent;
}

describe('getShortcutKey', () => {
	it('builds modifier + key strings', () => {
		expect(getShortcutKey(key({ key: 'Insert', code: 'Insert', ctrlKey: true }))).toBe('Ctrl+Insert');
		expect(getShortcutKey(key({ key: 'F5', code: 'F5' }))).toBe('F5');
		expect(getShortcutKey(key({ key: 'e', code: 'KeyE', ctrlKey: true }))).toBe('Ctrl+E');
	});

	it('recognizes Alt+N (New)', () => {
		expect(getShortcutKey(key({ key: 'n', code: 'KeyN', altKey: true }))).toBe(commonShortcuts.NEW);
	});

	it('uses the physical key for Option+N on macOS', () => {
		expect(getShortcutKey(key({ key: '˜', code: 'KeyN', altKey: true }))).toBe('Alt+N');
		expect(getShortcutKey(key({ key: 'Dead', code: 'KeyN', altKey: true }))).toBe('Alt+N');
	});

	it('leaves Alt+Arrow keys alone', () => {
		expect(getShortcutKey(key({ key: 'ArrowDown', code: 'ArrowDown', altKey: true }))).toBe('Alt+ArrowDown');
	});
});

describe('commonShortcuts', () => {
	it('never uses browser-reserved Ctrl+N for New', () => {
		expect(commonShortcuts.NEW).toBe('Alt+N');
	});
});

describe('shortcuts action', () => {
	it('ignores keys typed inside an element marked data-own-keys', () => {
		document.body.innerHTML = '<div id="list"><input id="search" /><div data-own-keys><input id="filter" /></div></div>';
		const list = document.getElementById('list')!;
		let opened = 0;
		const action = shortcuts(list, { Enter: () => { opened++; } });
		const press = (id: string) =>
			document.getElementById(id)!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
		press('filter');
		expect(opened).toBe(0);
		press('search');
		expect(opened).toBe(1);
		action.destroy();
	});
});

describe('AltGr in a field', () => {
	const key = (init: KeyboardEventInit, target: HTMLElement) => {
		const e = new KeyboardEvent('keydown', { bubbles: true, ...init });
		Object.defineProperty(e, 'target', { value: target });
		return e;
	};

	it('types @ (AltGr+Q, Ctrl+Alt on Windows) instead of running Ctrl+Alt+Q', () => {
		const input = document.createElement('input');
		expect(getShortcutKey(key({ key: '@', code: 'KeyQ', ctrlKey: true, altKey: true }, input))).toBe('@');
	});

	it('keeps Ctrl+Alt+Q a shortcut outside fields and when it gives the letter', () => {
		const div = document.createElement('div');
		const input = document.createElement('input');
		expect(getShortcutKey(key({ key: '@', code: 'KeyQ', ctrlKey: true, altKey: true }, div))).toBe('Ctrl+Alt+Q');
		expect(getShortcutKey(key({ key: 'q', code: 'KeyQ', ctrlKey: true, altKey: true }, input))).toBe('Ctrl+Alt+Q');
	});
});

describe('formatShortcutAs', () => {
	it('keeps the names as written in the standard style', () => {
		expect(formatShortcutAs('Ctrl+Alt+Q', 'standard')).toBe('Ctrl+Alt+Q');
		expect(formatShortcutAs('F7', 'standard')).toBe('F7');
	});

	it('shows the macOS symbols in Apple order without plus signs', () => {
		expect(formatShortcutAs('Ctrl+P', 'macos')).toBe('⌘P');
		expect(formatShortcutAs('Alt+Shift+T', 'macos')).toBe('⌥⇧T');
		expect(formatShortcutAs('Ctrl+Alt+Q', 'macos')).toBe('⌥⌘Q');
		expect(formatShortcutAs('Ctrl+Shift+F12', 'macos')).toBe('⇧⌘F12');
		expect(formatShortcutAs('Ctrl+Alt+F9', 'macos')).toBe('⌥⌘F9');
		expect(formatShortcutAs('Shift+F11', 'macos')).toBe('⇧F11');
		expect(formatShortcutAs('Alt+↓', 'macos')).toBe('⌥↓');
		expect(formatShortcutAs('Alt+Shift+…', 'macos')).toBe('⌥⇧…');
	});

	it('shows the special keys as their symbols', () => {
		expect(formatShortcutAs('Enter', 'macos')).toBe('↩');
		expect(formatShortcutAs('Esc', 'macos')).toBe('⎋');
		expect(formatShortcutAs('Backspace', 'macos')).toBe('⌫');
		expect(formatShortcutAs('Delete', 'macos')).toBe('⌦');
		expect(formatShortcutAs('Shift+Tab', 'macos')).toBe('⇧⇥');
		expect(formatShortcutAs('Ctrl+Up', 'macos')).toBe('⌘↑');
		expect(formatShortcutAs('PgUp', 'macos')).toBe('⇞');
		expect(formatShortcutAs('Ctrl+Home', 'macos')).toBe('⌘↖');
		expect(formatShortcutAs('F7', 'macos')).toBe('F7');
	});

	it('leaves words that are not keys alone', () => {
		expect(formatShortcutAs('Click+Drag', 'macos')).toBe('Click+Drag');
		expect(formatShortcutAs('Right-Click', 'macos')).toBe('Right-Click');
		expect(formatShortcutAs('Ctrl+Click', 'macos')).toBe('⌘Click');
		expect(formatShortcutAs('mo … su', 'macos')).toBe('mo … su');
		expect(formatShortcutAs('Ctrl++', 'macos')).toBe('⌘+');
		expect(formatShortcutAs('', 'macos')).toBe('');
	});
});
