import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'fs';
import { join, resolve } from 'path';

// Colors follow the theme (CLAUDE.md "Colors are theme variables"): components use the
// Tailwind colors that read the variables (gray, blue/primary, red/green/yellow = the status
// ramps) or rgb(var(--…)) — no hex or rgba() colors of their own, no other Tailwind hues.

const src = resolve(__dirname, '../../..');

function files(dir: string): string[] {
	return readdirSync(dir).flatMap((name) => {
		const p = join(dir, name);
		if (statSync(p).isDirectory()) return name === '__tests__' ? [] : files(p);
		return /\.(svelte|ts)$/.test(name) && !name.endsWith('.test.ts') ? [p] : [];
	});
}

// Files allowed their own colors: the detached shortcuts window, the theme code itself
const exempt = [/routes[\\/]help[\\/]/, /lib[\\/]theme[\\/]/];

const otherHue =
	/\b(?:bg|text|border|ring|from|to|via|fill|stroke|outline|divide|decoration|shadow)-(?:orange|amber|lime|emerald|teal|cyan|sky|indigo|violet|purple|fuchsia|pink|rose|slate|zinc|neutral|stone)-\d{2,3}\b/;
// a hex or rgb()/rgba() color with literal numbers in a style (white/black shades excepted)
const literalColor = /(?:#(?:[0-9a-f]{6}|[0-9a-f]{3})\b|rgba?\(\s*\d+\s*,\s*\d+\s*,\s*\d+)/gi;
const neutral = /^(?:#fff(?:fff)?|#000(?:000)?|rgba?\(\s*(?:255\s*,\s*255\s*,\s*255|0\s*,\s*0\s*,\s*0|30\s*,\s*30\s*,\s*30))$/i;

describe('status and accent colors follow the theme', () => {
	const all = files(src).filter((f) => !exempt.some((e) => e.test(f)));

	it('no Tailwind hues outside the theme colors', () => {
		const found = all.flatMap((f) =>
			readFileSync(f, 'utf8')
				.split('\n')
				.flatMap((line, i) => (otherHue.test(line) ? [`${f.slice(src.length + 1)}:${i + 1}: ${line.trim()}`] : []))
		);
		expect(found).toEqual([]);
	});

	it('no literal colors in component styles', () => {
		const found = all
			.filter((f) => f.endsWith('.svelte'))
			.flatMap((f) => {
				const text = readFileSync(f, 'utf8');
				const style = text.slice(text.indexOf('<style'));
				if (style.length === text.length && !text.includes('<style')) return [];
				return [...style.matchAll(literalColor)]
					.map((m) => m[0])
					.filter((c) => !neutral.test(c))
					.map((c) => `${f.slice(src.length + 1)}: ${c}`);
			});
		expect(found).toEqual([]);
	});
});
