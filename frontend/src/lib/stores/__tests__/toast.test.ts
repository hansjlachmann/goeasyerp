import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { get } from 'svelte/store';
import { toastStore, toast } from '../toast';

// Mock crypto.randomUUID
vi.stubGlobal('crypto', {
	randomUUID: vi.fn(() => 'test-uuid-' + Math.random().toString(36).substring(7))
});

describe('toastStore', () => {
	beforeEach(() => {
		vi.useFakeTimers();
		// Clear all toasts before each test
		const state = get(toastStore);
		state.toasts.forEach(t => toastStore.removeToast(t.id));
	});

	afterEach(() => {
		vi.useRealTimers();
	});

	describe('addToast', () => {
		it('adds a toast with default values', () => {
			toastStore.addToast('Test message');
			const state = get(toastStore);

			expect(state.toasts).toHaveLength(1);
			expect(state.toasts[0].message).toBe('Test message');
			expect(state.toasts[0].type).toBe('info');
		});

		it('adds a toast with custom type', () => {
			toastStore.addToast('Error message', 'error');
			const state = get(toastStore);

			expect(state.toasts[0].type).toBe('error');
		});

		it('returns toast id', () => {
			const id = toastStore.addToast('Test');
			expect(id).toBeDefined();
			expect(typeof id).toBe('string');
		});

		it('adds multiple toasts', () => {
			toastStore.addToast('First');
			toastStore.addToast('Second');
			toastStore.addToast('Third');
			const state = get(toastStore);

			expect(state.toasts).toHaveLength(3);
		});

		it('never goes away by itself, also not an error or a success', () => {
			toastStore.success('Done');
			toastStore.error('Failed');
			toastStore.info('Note');

			vi.advanceTimersByTime(60 * 60 * 1000);
			expect(get(toastStore).toasts).toHaveLength(3);
		});
	});

	describe('removeToast', () => {
		it('removes a toast by id', () => {
			const id = toastStore.addToast('To remove', 'info');
			expect(get(toastStore).toasts).toHaveLength(1);

			toastStore.removeToast(id);
			expect(get(toastStore).toasts).toHaveLength(0);
		});

		it('only removes the specified toast', () => {
			toastStore.addToast('First', 'info');
			const id = toastStore.addToast('Second', 'info');
			toastStore.addToast('Third', 'info');

			toastStore.removeToast(id);
			const state = get(toastStore);

			expect(state.toasts).toHaveLength(2);
			expect(state.toasts.find(t => t.message === 'Second')).toBeUndefined();
		});

		it('handles removing non-existent id gracefully', () => {
			toastStore.addToast('Test', 'info');
			toastStore.removeToast('non-existent');
			expect(get(toastStore).toasts).toHaveLength(1);
		});
	});

	describe('closeNewest', () => {
		it('closes the newest message first, one per call', () => {
			toastStore.addToast('First');
			toastStore.addToast('Second');

			expect(toastStore.closeNewest()).toBe(true);
			expect(get(toastStore).toasts.map(t => t.message)).toEqual(['First']);
			expect(toastStore.closeNewest()).toBe(true);
			expect(get(toastStore).toasts).toHaveLength(0);
		});

		it('says false when no message is shown', () => {
			expect(toastStore.closeNewest()).toBe(false);
		});
	});

	describe('convenience methods', () => {
		it('success adds a success toast', () => {
			toastStore.success('Success!');
			const state = get(toastStore);

			expect(state.toasts[0].type).toBe('success');
			expect(state.toasts[0].message).toBe('Success!');
		});

		it('error adds an error toast', () => {
			toastStore.error('Error!');
			const state = get(toastStore);

			expect(state.toasts[0].type).toBe('error');
		});

		it('warning adds a warning toast', () => {
			toastStore.warning('Warning!');
			const state = get(toastStore);

			expect(state.toasts[0].type).toBe('warning');
		});

		it('info adds an info toast', () => {
			toastStore.info('Info!');
			const state = get(toastStore);

			expect(state.toasts[0].type).toBe('info');
		});
	});
});

describe('toast shorthand', () => {
	beforeEach(() => {
		vi.useFakeTimers();
		const state = get(toastStore);
		state.toasts.forEach(t => toast.remove(t.id));
	});

	afterEach(() => {
		vi.useRealTimers();
	});

	it('toast.success works', () => {
		toast.success('Success via shorthand');
		expect(get(toastStore).toasts[0].type).toBe('success');
	});

	it('toast.error works', () => {
		toast.error('Error via shorthand');
		expect(get(toastStore).toasts[0].type).toBe('error');
	});

	it('toast.warning works', () => {
		toast.warning('Warning via shorthand');
		expect(get(toastStore).toasts[0].type).toBe('warning');
	});

	it('toast.info works', () => {
		toast.info('Info via shorthand');
		expect(get(toastStore).toasts[0].type).toBe('info');
	});

	it('toast.remove works', () => {
		const id = toast.success('To remove');
		expect(get(toastStore).toasts).toHaveLength(1);

		toast.remove(id);
		expect(get(toastStore).toasts).toHaveLength(0);
	});
});
