// Keyboard shortcut utility for keyboard navigation

export type ShortcutHandler = (event: KeyboardEvent) => void | boolean;

export interface ShortcutMap {
	[key: string]: ShortcutHandler;
}

// Normalize shortcut key names to a consistent format
// This handles common aliases like "Esc" -> "Escape"
function normalizeKeyName(key: string): string {
	const aliases: Record<string, string> = {
		'Esc': 'Escape',
		'Del': 'Delete',
		'Ins': 'Insert',
		'PgUp': 'PageUp',
		'PgDn': 'PageDown',
		'PgDown': 'PageDown',
	};
	return aliases[key] || key;
}

// Parse keyboard event to shortcut string (e.g., "Alt+N", "F5")
export function getShortcutKey(event: KeyboardEvent): string {
	// A character typed with AltGr into a field is text, never a shortcut: on Windows AltGr is
	// Ctrl+Alt, and AltGr+Q types @ with Nordic keyboards (it would run Ctrl+Alt+Q, Navigate)
	if (typedWithAltGr(event)) return event.key;

	const parts: string[] = [];

	if (event.ctrlKey || event.metaKey) parts.push('Ctrl');
	if (event.altKey) parts.push('Alt');
	if (event.shiftKey) parts.push('Shift');

	// Normalize key name
	let key = event.key;
	if (key === ' ') key = 'Space';
	if (key.length === 1) key = key.toUpperCase();
	// With Alt, use the physical key: on macOS Option+N reports a composed character
	// ("˜" or "Dead") as event.key instead of "n"
	if (event.altKey && /^(Key[A-Z]|Digit[0-9])$/.test(event.code)) key = event.code.slice(-1);

	parts.push(key);

	return parts.join('+');
}

// Ctrl+Alt (AltGr) gave a character other than the key's own letter, in a field that takes text
export function typedWithAltGr(event: KeyboardEvent): boolean {
	if (!event.ctrlKey || !event.altKey || event.key.length !== 1) return false;
	const altGraph = typeof event.getModifierState === 'function' && event.getModifierState('AltGraph');
	const ownLetter = /^Key[A-Z]$/.test(event.code) && event.key.toUpperCase() === event.code.slice(-1);
	if (!altGraph && ownLetter) return false;
	const target = event.target as HTMLElement | null;
	return !!target && (target instanceof HTMLInputElement || target instanceof HTMLTextAreaElement || target.isContentEditable);
}

// Normalize a shortcut string from page definitions
// Converts aliases like "Esc" to "Escape" for consistent matching
export function normalizeShortcut(shortcut: string): string {
	const parts = shortcut.split('+');
	const normalizedParts = parts.map(part => normalizeKeyName(part));
	return normalizedParts.join('+');
}

// Svelte action for keyboard shortcuts
export function shortcuts(node: HTMLElement, shortcutMap: ShortcutMap) {
	function handleKeydown(event: KeyboardEvent) {
		// Elements marked data-own-keys inside this node (the filter pane, a dropdown, a card's
		// subpage) handle their own keys — not one around the node (a subpage's own list). Checked
		// here because Svelte delegates onkeydown to the app root: a stopPropagation there
		// comes after this native listener has already run.
		const ownKeys = (event.target as HTMLElement | null)?.closest?.('[data-own-keys]');
		if (ownKeys && ownKeys !== node && node.contains(ownKeys)) return;
		const shortcutKey = getShortcutKey(event);
		const handler = shortcutMap[shortcutKey];

		if (handler) {
			try {
				const result = handler(event);
				// Prevent default unless handler returns false
				if (result !== false) {
					event.preventDefault();
					event.stopPropagation();
				}
			} catch (err) {
				console.error('Error in shortcut handler:', err);
				// Still prevent default to avoid unexpected behavior
				event.preventDefault();
				event.stopPropagation();
			}
		}
	}

	node.addEventListener('keydown', handleKeydown);

	return {
		update(newShortcutMap: ShortcutMap) {
			shortcutMap = newShortcutMap;
		},
		destroy() {
			node.removeEventListener('keydown', handleKeydown);
		}
	};
}

// Common shortcuts. New is Alt+N as in the classic ERP web client:
// browsers reserve Ctrl+N (new window) and never pass it to the page.
export const commonShortcuts = {
	NEW: 'Alt+N',
	EDIT: 'Ctrl+E',
	DELETE: 'Ctrl+D',
	SAVE: 'Ctrl+S',
	FIND: 'Ctrl+F',
	REFRESH: 'F5',
	FIRST: 'Ctrl+Home',
	LAST: 'Ctrl+End',
	NEXT: 'PageDown',
	PREVIOUS: 'PageUp',
	RENAME: 'F2',
	CANCEL: 'Escape',
	FILTER: 'Ctrl+F7', // Table Filter: show/hide the filter pane
	CLOSE: 'Alt+F4'
};

// Helper to create shortcut map from actions
export function createShortcutMap(actions: {
	onNew?: () => void;
	onEdit?: () => void;
	onDelete?: () => void;
	onSave?: () => void;
	onFind?: () => void;
	onRefresh?: () => void;
	onFirst?: () => void;
	onLast?: () => void;
	onNext?: () => void;
	onPrevious?: () => void;
	onRename?: () => void;
	onCancel?: () => void;
	onClose?: () => void;
}): ShortcutMap {
	const map: ShortcutMap = {};

	if (actions.onNew) map[commonShortcuts.NEW] = actions.onNew;
	if (actions.onEdit) map[commonShortcuts.EDIT] = actions.onEdit;
	if (actions.onDelete) map[commonShortcuts.DELETE] = actions.onDelete;
	if (actions.onSave) map[commonShortcuts.SAVE] = actions.onSave;
	if (actions.onFind) map[commonShortcuts.FIND] = actions.onFind;
	if (actions.onRefresh) map[commonShortcuts.REFRESH] = actions.onRefresh;
	if (actions.onFirst) map[commonShortcuts.FIRST] = actions.onFirst;
	if (actions.onLast) map[commonShortcuts.LAST] = actions.onLast;
	if (actions.onNext) map[commonShortcuts.NEXT] = actions.onNext;
	if (actions.onPrevious) map[commonShortcuts.PREVIOUS] = actions.onPrevious;
	if (actions.onRename) map[commonShortcuts.RENAME] = actions.onRename;
	if (actions.onCancel) map[commonShortcuts.CANCEL] = actions.onCancel;
	if (actions.onClose) map[commonShortcuts.CLOSE] = actions.onClose;

	return map;
}

// --- Showing shortcuts (My Settings: Shortcut Keys; utils/shortcutDisplay.svelte.ts) ---

/** standard: the names as written (Ctrl+P); macos: Apple's symbols (⌘P) */
export type ShortcutStyle = 'standard' | 'macos';

const MAC_MODIFIERS: Record<string, string> = { Ctrl: '⌘', Alt: '⌥', Shift: '⇧' };
// Apple's order of modifier symbols: Control, Option, Shift, Command
const MAC_ORDER = ['⌃', '⌥', '⇧', '⌘'];
const MAC_KEYS: Record<string, string> = {
	Enter: '↩',
	Esc: '⎋',
	Escape: '⎋',
	Backspace: '⌫',
	Delete: '⌦',
	Del: '⌦',
	Tab: '⇥',
	PgUp: '⇞',
	PageUp: '⇞',
	PgDn: '⇟',
	PageDown: '⇟',
	Home: '↖',
	End: '↘',
	Up: '↑',
	Down: '↓',
	Left: '←',
	Right: '→',
	ArrowUp: '↑',
	ArrowDown: '↓',
	ArrowLeft: '←',
	ArrowRight: '→'
};

/**
 * A shortcut as written in the page definitions (Ctrl+Alt+Shift+Key) in a style: as written, or
 * with the macOS symbols in Apple's order and no plus signs (Ctrl+Alt+Q → ⌥⌘Q). Words that are
 * not keys (Click, Right-Click, 05) stay as they are.
 */
export function formatShortcutAs(shortcut: string, style: ShortcutStyle): string {
	if (style !== 'macos' || !shortcut) return shortcut;
	const parts = shortcut.split('+');
	// "+" itself as the key (Ctrl++): the empty parts at the end
	let key = parts.pop() ?? '';
	if (key === '' && parts.length > 0 && parts[parts.length - 1] === '') {
		parts.pop();
		key = '+';
	}
	if (!parts.every((p) => p in MAC_MODIFIERS)) return shortcut; // not a key combination
	const mods = parts.map((p) => MAC_MODIFIERS[p]).sort((a, b) => MAC_ORDER.indexOf(a) - MAC_ORDER.indexOf(b));
	return mods.join('') + (MAC_KEYS[key] ?? key);
}
