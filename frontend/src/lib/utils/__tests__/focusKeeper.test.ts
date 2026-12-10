import { describe, it, expect, afterEach } from 'vitest';
import { keepFocusOnMouseDown, focusToRestore, installFocusKeeper } from '../focusKeeper';

function html(markup: string) {
	document.body.innerHTML = markup;
}
const el = (sel: string) => document.querySelector(sel) as HTMLElement;

afterEach(() => {
	document.body.innerHTML = '';
});

describe('keepFocusOnMouseDown', () => {
	it('keeps the cursor on a click into an empty area', () => {
		html('<main><div id="margin"><span id="text">x</span></div><input id="field" /></main>');
		expect(keepFocusOnMouseDown(el('#margin'))).toBe(true);
		expect(keepFocusOnMouseDown(el('#text'))).toBe(true);
	});

	it('lets fields, buttons, links and focusable areas take the cursor in the page', () => {
		html(`<main>
			<input id="field" /><button id="btn"><span id="inner">B</span></button>
			<a id="link" href="/x">L</a>
			<div tabindex="0" id="list"><div id="cell">c</div></div>
		</main>`);
		for (const id of ['#field', '#btn', '#inner', '#link', '#list', '#cell']) {
			expect(keepFocusOnMouseDown(el(id))).toBe(false);
		}
	});

	it('never lets the app bar or the breadcrumb take the cursor, except their fields', () => {
		html(`<nav data-no-mouse-focus>
			<a id="home" href="/"><svg id="icon"></svg></a><button id="user">U</button>
			<div id="bar"></div><input id="search" />
		</nav>`);
		expect(keepFocusOnMouseDown(el('#home'))).toBe(true);
		expect(keepFocusOnMouseDown(document.querySelector('#icon'))).toBe(true);
		expect(keepFocusOnMouseDown(el('#user'))).toBe(true);
		expect(keepFocusOnMouseDown(el('#bar'))).toBe(true);
		expect(keepFocusOnMouseDown(el('#search'))).toBe(false);
	});

	it('leaves message text selectable', () => {
		html('<div role="alert"><p id="msg">Saved</p></div><p class="select-text" id="dlg">Text</p>');
		expect(keepFocusOnMouseDown(el('#msg'))).toBe(false);
		expect(keepFocusOnMouseDown(el('#dlg'))).toBe(false);
	});
});

describe('focusToRestore', () => {
	it('gives the last element back when the cursor is nowhere', () => {
		html('<input id="a" />');
		expect(focusToRestore(document.body, el('#a'), document)).toBe(el('#a'));
	});

	it('leaves a cursor that is somewhere', () => {
		html('<input id="a" /><input id="b" />');
		expect(focusToRestore(el('#b'), el('#a'), document)).toBeNull();
	});

	it('does not go back to a removed element', () => {
		html('<input id="a" />');
		const a = el('#a');
		a.remove();
		expect(focusToRestore(document.body, a, document)).toBeNull();
	});

	it('does not go back under an open modal', () => {
		html('<input id="page" /><div aria-modal="true"><input id="dlg" /></div>');
		expect(focusToRestore(document.body, el('#page'), document)).toBeNull();
		expect(focusToRestore(document.body, el('#dlg'), document)).toBe(el('#dlg'));
	});
});

describe('installFocusKeeper', () => {
	it('prevents the mouse press on empty areas and puts the cursor back on a key', () => {
		html('<div id="margin"></div><input id="a" /><nav data-no-mouse-focus><a id="home" href="/">H</a></nav>');
		const remove = installFocusKeeper(window);
		try {
			el('#a').focus();
			const press = new MouseEvent('mousedown', { bubbles: true, cancelable: true, button: 0 });
			el('#margin').dispatchEvent(press);
			expect(press.defaultPrevented).toBe(true);
			const home = new MouseEvent('mousedown', { bubbles: true, cancelable: true, button: 0 });
			el('#home').dispatchEvent(home);
			expect(home.defaultPrevented).toBe(true);

			el('#a').blur();
			expect(document.activeElement).toBe(document.body);
			window.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown' }));
			expect(document.activeElement).toBe(el('#a'));
		} finally {
			remove();
		}
	});
});
