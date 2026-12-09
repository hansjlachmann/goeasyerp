<script lang="ts">
	import { onMount } from 'svelte';
	import { toastStore } from '#lib/stores/toast.js';
	import Toast from './Toast.svelte';

	// Messages stay until the user closes them: × on the message, or Enter / Esc, which close the
	// newest message shown before the key does anything else (window, capture phase: ahead of the
	// pages', dialogs' and fields' own handlers)
	function closeOnKey(event: KeyboardEvent) {
		if (event.key !== 'Enter' && event.key !== 'Escape') return;
		if (event.ctrlKey || event.altKey || event.metaKey || event.shiftKey) return;
		if (event.isComposing || event.repeat) return;
		if (!toastStore.closeNewest()) return;
		event.preventDefault();
		event.stopImmediatePropagation();
	}

	onMount(() => {
		window.addEventListener('keydown', closeOnKey, true);
		return () => window.removeEventListener('keydown', closeOnKey, true);
	});
</script>

{#if $toastStore.toasts.length > 0}
	<div class="toast-container" aria-live="polite">
		{#each $toastStore.toasts as toast (toast.id)}
			<Toast
				message={toast.message}
				type={toast.type}
				onclose={() => toastStore.removeToast(toast.id)}
			/>
		{/each}
	</div>
{/if}

<style>
	@reference '../../app.css';
	.toast-container {
		@apply fixed bottom-4 right-4;
		/* above modals (z-50) and floating menus (1000): a message about a modal card shows over it */
		z-index: 1100;
		@apply flex flex-col gap-2;
	}
</style>
