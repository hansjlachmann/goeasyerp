// How keyboard shortcuts are shown (My Settings: Shortcut Keys). Display only: the keys work the
// same on every platform (getShortcutKey takes ⌘ as Ctrl and ⌥ as Alt). Automatic follows the
// browser's platform; the user may fix it to the Windows/Linux names or the macOS symbols.
import { formatShortcutAs, type ShortcutStyle } from './shortcuts.js';

/** The My Settings value: '' (automatic), 'standard' or 'macos' */
export type ShortcutKeysSetting = '' | 'standard' | 'macos';

/** The style of this browser's platform */
export function platformShortcutStyle(nav: Navigator | undefined = globalThis.navigator): ShortcutStyle {
	if (!nav) return 'standard';
	const uaPlatform = (nav as Navigator & { userAgentData?: { platform?: string } }).userAgentData?.platform;
	const platform = uaPlatform || nav.platform || '';
	return /mac|iphone|ipad|ipod/i.test(platform) ? 'macos' : 'standard';
}

/** The style a setting gives in this browser */
export function shortcutStyleFor(setting: string | undefined, nav?: Navigator): ShortcutStyle {
	if (setting === 'standard' || setting === 'macos') return setting;
	return platformShortcutStyle(nav);
}

let style = $state<ShortcutStyle>(platformShortcutStyle());

/** Applies the user's setting (My Settings, the cached copy before the first page) */
export function setShortcutKeys(setting: string | undefined) {
	style = shortcutStyleFor(setting);
}

/** The style in use */
export function shortcutStyle(): ShortcutStyle {
	return style;
}

/** A shortcut as the user sees it: Ctrl+P, or ⌘P on macOS. Reactive in templates. */
export function formatShortcut(key: string): string {
	return formatShortcutAs(key, style);
}
