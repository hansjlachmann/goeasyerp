<script lang="ts">
	// The Attachments part of a card (a section with attachments: true): the files attached to the
	// card's record (Document Attachment, by its RecordID) — attach, download, preview (PDF and
	// pictures), delete. The server decides who may: reading the record's table lists and
	// downloads, changing it attaches and deletes.
	import ActionButton from '#lib/components/ActionButton.svelte';
	import { t, ATTACH, BTN } from '#lib/services/i18n.svelte.js';
	import { confirm } from '#lib/stores/confirm.js';
	import { toast } from '#lib/stores/toast.js';
	import { currentLanguage } from '#lib/stores/session.js';
	import { formatDateTime } from '#lib/utils/fieldHelpers.js';
	import { openFile } from '#lib/utils/fileAction.js';
	import { formatFileSize } from '#lib/utils/fileSize.js';

	interface Attachment {
		entry_no: number;
		file_name: string;
		file_size: number;
		description: string;
		attached_by: string;
		attached_at: string;
		previewable: boolean;
	}

	interface Props {
		table: string; // the card's source table (registry name)
		recordKey: string; // the saved record's key, as the table API writes it
	}

	let { table, recordKey }: Props = $props();

	let recordId = $state('');
	let attachments = $state<Attachment[]>([]);
	let selected = $state<number | null>(null);
	let busy = $state(false);
	let fileInput: HTMLInputElement | null = $state(null);
	const locale = $derived($currentLanguage ?? 'en-US');
	const current = $derived(attachments.find((a) => a.entry_no === selected) ?? null);

	async function load() {
		const params = new URLSearchParams({ table, key: recordKey });
		const response = await fetch(`/api/attachments?${params}`);
		const result = await response.json().catch(() => ({}));
		if (!response.ok || result.success === false) {
			// no permission for the record's table: the part stays empty, without a message
			attachments = [];
			recordId = '';
			return;
		}
		recordId = result.data.record_id;
		attachments = result.data.attachments ?? [];
		if (!attachments.some((a) => a.entry_no === selected)) selected = attachments[0]?.entry_no ?? null;
	}

	$effect(() => {
		void table;
		void recordKey;
		load();
	});

	async function upload(event: Event) {
		const input = event.currentTarget as HTMLInputElement;
		const files = Array.from(input.files ?? []);
		input.value = '';
		if (!recordId || files.length === 0) return;
		busy = true;
		try {
			for (const file of files) {
				const form = new FormData();
				form.append('record_id', recordId);
				form.append('file', file, file.name);
				const response = await fetch('/api/attachments', { method: 'POST', body: form });
				const result = await response.json().catch(() => ({}));
				if (!response.ok || result.success === false) {
					toast.error(result.error ?? response.statusText);
					continue;
				}
				selected = result.data.entry_no;
			}
		} finally {
			busy = false;
			await load();
		}
	}

	function remove(a: Attachment) {
		confirm.show(t(ATTACH.DELETE_TITLE), t(ATTACH.DELETE_CONFIRM, a.file_name), async () => {
			const response = await fetch(`/api/attachments/${a.entry_no}`, { method: 'DELETE' });
			const result = await response.json().catch(() => ({}));
			if (!response.ok || result.success === false) {
				toast.error(result.error ?? response.statusText);
				return;
			}
			await load();
		});
	}

	function onRowKey(e: KeyboardEvent, a: Attachment) {
		if (e.key === 'Enter') {
			e.preventDefault();
			openFile(`/api/attachments/${a.entry_no}/${a.previewable ? 'preview' : 'download'}`, a.previewable);
		}
	}
</script>

<div class="attachments-part">
	<div class="attachments-bar">
		<span class="attachments-count">
			{attachments.length === 1 ? t(ATTACH.COUNT_ONE) : t(ATTACH.COUNT, String(attachments.length))}
		</span>
		<ActionButton caption={t(ATTACH.UPLOAD)} image="Attach" disabled={!recordId || busy} onclick={() => fileInput?.click()} />
		<ActionButton caption={t(BTN.DOWNLOAD)} image="Export" disabled={!current} onclick={() => current && openFile(`/api/attachments/${current.entry_no}/download`, false)} />
		<ActionButton caption={t(BTN.PREVIEW)} image="Search" disabled={!current?.previewable} onclick={() => current && openFile(`/api/attachments/${current.entry_no}/preview`, true)} />
		<ActionButton caption={t(BTN.DELETE)} image="Delete" disabled={!current} onclick={() => current && remove(current)} />
		<input bind:this={fileInput} type="file" multiple class="attachments-file" onchange={upload} />
	</div>
	{#if attachments.length === 0}
		<p class="attachments-none">{t(ATTACH.NONE)}</p>
	{:else}
		<table class="attachments-table">
			<thead>
				<tr>
					<th>{t(ATTACH.FILE_NAME)}</th>
					<th class="numeric">{t(ATTACH.SIZE)}</th>
					<th>{t(ATTACH.BY)}</th>
					<th>{t(ATTACH.AT)}</th>
				</tr>
			</thead>
			<tbody>
				{#each attachments as a (a.entry_no)}
					<tr
						class:selected={a.entry_no === selected}
						tabindex="0"
						onclick={() => (selected = a.entry_no)}
						onfocus={() => (selected = a.entry_no)}
						ondblclick={() => openFile(`/api/attachments/${a.entry_no}/${a.previewable ? 'preview' : 'download'}`, a.previewable)}
						onkeydown={(e) => onRowKey(e, a)}
						title={a.description || a.file_name}
					>
						<td class="file-name">{a.file_name}</td>
						<td class="numeric amount">{formatFileSize(a.file_size, locale)}</td>
						<td>{a.attached_by}</td>
						<td>{formatDateTime(a.attached_at, locale)}</td>
					</tr>
				{/each}
			</tbody>
		</table>
	{/if}
</div>

<style>
	.attachments-part {
		display: flex;
		flex-direction: column;
		gap: 0.5rem;
	}
	.attachments-bar {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.25rem;
	}
	.attachments-count {
		font-size: 0.875rem;
		color: rgb(var(--gray-600));
		margin-right: 0.75rem;
	}
	:global(.dark) .attachments-count {
		color: rgb(var(--gray-400));
	}
	.attachments-file {
		display: none;
	}
	.attachments-none {
		font-size: 0.875rem;
		color: rgb(var(--gray-500));
	}
	.attachments-table {
		width: 100%;
		border-collapse: collapse;
		font-size: 0.875rem;
	}
	.attachments-table th {
		text-align: left;
		font-weight: 600;
		padding: 0.25rem 0.5rem;
		border-bottom: 1px solid rgb(var(--gray-300));
		color: rgb(var(--gray-700));
	}
	:global(.dark) .attachments-table th {
		border-bottom-color: rgb(var(--gray-700));
		color: rgb(var(--gray-300));
	}
	.attachments-table td {
		padding: 0.25rem 0.5rem;
		border-bottom: 1px solid rgb(var(--gray-200));
	}
	:global(.dark) .attachments-table td {
		border-bottom-color: rgb(var(--gray-800));
	}
	.attachments-table .numeric {
		text-align: right;
	}
	.attachments-table tr {
		cursor: default;
		outline: none;
	}
	.attachments-table tbody tr.selected {
		background: rgb(var(--row-selected));
	}
	.attachments-table tbody tr:focus-visible {
		box-shadow: inset 0 0 0 2px rgb(var(--accent-500));
	}
	.file-name {
		overflow-wrap: anywhere;
	}
</style>
