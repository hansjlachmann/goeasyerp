// Keeps the cursor in the page: a mouse click never leaves it where the keys do not work.
//
// - A click on an area that cannot hold the cursor (empty margins, the app bar's background,
//   plain text) does not take it away: the field, list or menu entry keeps it.
// - The app bar and the breadcrumb (marked `data-no-mouse-focus`) work with the mouse but never
//   take the cursor: their buttons and links (Home …) do what they do and the cursor stays in
//   the page. Keyboard users can still Tab to them.
// - Should the cursor still end up nowhere (the element that had it was drawn again or removed),
//   the next key puts it back where it was last.

const FOCUSABLE =
	'input, textarea, select, button, a[href], label, summary, iframe, audio, video, [tabindex], [contenteditable=""], [contenteditable="true"], [draggable="true"]';

// Fields keep the mouse even inside the app bar (a search box would need it)
const FIELDS = 'input, textarea, select, [contenteditable=""], [contenteditable="true"]';

// Text the user may want to select and copy (a message, a dialog's text)
const SELECTABLE_TEXT = '[role="alert"], .select-text';

const NO_MOUSE_FOCUS = '[data-no-mouse-focus]';

// Whether a mouse press on the target should be kept from moving the cursor
export function keepFocusOnMouseDown(target: EventTarget | null): boolean {
	if (!(target instanceof Element)) return false;
	if (target.closest(NO_MOUSE_FOCUS)) return !target.closest(FIELDS);
	if (target.closest(SELECTABLE_TEXT)) return false;
	return !target.closest(FOCUSABLE);
}

// The element the cursor goes back to on a key, or null when it should stay as it is
export function focusToRestore(active: Element | null, last: HTMLElement | null, doc: Document): HTMLElement | null {
	if (active && active !== doc.body && active !== doc.documentElement) return null;
	if (!last || !last.isConnected || last.closest(NO_MOUSE_FOCUS)) return null;
	// a modal over the page has the keyboard: only an element inside the top one
	const modals = doc.querySelectorAll('[aria-modal="true"]');
	const top = modals.length ? modals[modals.length - 1] : null;
	if (top && !top.contains(last)) return null;
	return last;
}

// Installs the handlers on the window; returns the function that removes them
export function installFocusKeeper(win: Window = window): () => void {
	const doc = win.document;
	let last: HTMLElement | null = null;

	const onMouseDown = (event: MouseEvent) => {
		if (event.button !== 0) return;
		if (keepFocusOnMouseDown(event.target)) event.preventDefault();
	};
	const onFocusIn = (event: FocusEvent) => {
		const target = event.target;
		if (target instanceof HTMLElement && !target.closest(NO_MOUSE_FOCUS)) last = target;
	};
	const onKeyDown = (event: KeyboardEvent) => {
		const target = focusToRestore(doc.activeElement, last, doc);
		// the key still goes on to the page's own key handlers
		if (target) target.focus({ preventScroll: true });
	};

	win.addEventListener('mousedown', onMouseDown, true);
	win.addEventListener('focusin', onFocusIn, true);
	win.addEventListener('keydown', onKeyDown, true);
	return () => {
		win.removeEventListener('mousedown', onMouseDown, true);
		win.removeEventListener('focusin', onFocusIn, true);
		win.removeEventListener('keydown', onKeyDown, true);
	};
}
