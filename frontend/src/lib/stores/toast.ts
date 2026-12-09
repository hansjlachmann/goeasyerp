import { writable } from 'svelte/store';

export type ToastType = 'success' | 'error' | 'warning' | 'info';

export interface Toast {
	id: string;
	message: string;
	type: ToastType;
}

interface ToastStore {
	toasts: Toast[];
}

// Generate unique ID - fallback for non-secure contexts (HTTP without localhost)
function generateId(): string {
	if (typeof crypto !== 'undefined' && crypto.randomUUID) {
		return crypto.randomUUID();
	}
	// Fallback for non-secure contexts
	return 'xxxx-xxxx-xxxx-xxxx'.replace(/x/g, () =>
		Math.floor(Math.random() * 16).toString(16)
	);
}

function createToastStore() {
	const { subscribe, update } = writable<ToastStore>({ toasts: [] });

	// A message stays until the user closes it (×, Enter or Esc): it never goes away by itself,
	// so a user who was away from the screen can still read it
	function addToast(message: string, type: ToastType = 'info') {
		const id = generateId();
		const toast: Toast = { id, message, type };

		update(state => ({
			toasts: [...state.toasts, toast]
		}));

		return id;
	}

	function removeToast(id: string) {
		update(state => ({
			toasts: state.toasts.filter(t => t.id !== id)
		}));
	}

	/** Closes the newest message; false when none is shown */
	function closeNewest(): boolean {
		let closed = false;
		update(state => {
			if (state.toasts.length === 0) return state;
			closed = true;
			return { toasts: state.toasts.slice(0, -1) };
		});
		return closed;
	}

	return {
		subscribe,
		addToast,
		removeToast,
		closeNewest,
		// Convenience methods
		success: (message: string) => addToast(message, 'success'),
		error: (message: string) => addToast(message, 'error'),
		warning: (message: string) => addToast(message, 'warning'),
		info: (message: string) => addToast(message, 'info')
	};
}

export const toastStore = createToastStore();

// Export convenience functions for direct import
export const toast = {
	success: toastStore.success,
	error: toastStore.error,
	warning: toastStore.warning,
	info: toastStore.info,
	remove: toastStore.removeToast
};
