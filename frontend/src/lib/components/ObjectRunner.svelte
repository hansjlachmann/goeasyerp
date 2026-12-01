<script lang="ts">
	// Runs a page object — a codeunit, a report or a registered function (run_object) — with a
	// record, through the job API, and shows its dialogs: progress, questions, input / StrMenu /
	// request pages, a page it opens (RunModal) and its message box. Used by card pages; list
	// pages have the same dialogs inline.
	import Modal from './Modal.svelte';
	import ProgressModal from './ProgressModal.svelte';
	import PageRenderer from './pages/PageRenderer.svelte';
	import PageFrames from './pages/PageFrames.svelte';
	import { startJob, type ErrorDetails } from '#lib/services/jobs.js';
	import { printoutOf } from '#lib/utils/printout.js';
	import { goto } from '$app/navigation';
	import { openPagePath } from '#lib/utils/runPage.js';
	import { toast } from '#lib/stores/toast.js';
	import { t, MSG, ERR, BTN } from '#lib/services/i18n.svelte.js';
	import type { DialogResult } from '#lib/types/api.js';
	import type { RequestDataItem, RequestInputField } from '#lib/types/pages.js';

	interface Props {
		// After a run: refresh = the result asked for it (or an async job ran)
		ondone?: (refresh: boolean) => void;
	}
	let { ondone }: Props = $props();

	let progressOpen = $state(false);
	let progressTitle = $state('');
	let progressValue = $state(0);
	let progressMessage = $state('');
	let progressError = $state('');
	let progressErrorDetails = $state<ErrorDetails | null>(null); // what lies behind the error (Show Entries)
	let confirmMode = $state(false);
	let confirmMessage = $state('');
	let confirmCallback = $state<((r: boolean) => void) | undefined>(undefined);
	let inputMode = $state(false);
	let inputFields = $state<RequestInputField[]>([]);
	let inputDataItems = $state<RequestDataItem[]>([]);
	let optionsCaption = $state('');
	let printed = $state(false); // a printed report's request page
	let defaultOutput = $state('preview'); // its first output (Printer Selection)
	let inputCallback = $state<((v: Record<string, string> | null) => void) | undefined>(undefined);
	let runPage = $state<{
		pageId: number;
		filters: import('#lib/types/api.js').TableFilter[];
		select?: string;
		lookupMode: boolean;
		flowFilters?: import('#lib/types/api.js').TableFilter[]; // the record's FlowFilters (SetTableView)
		fixedFilters?: import('#lib/types/api.js').FixedFilter[]; // its filters of the groups other than 0 (kept)
		params?: Record<string, string>; // the page's parameters (Page.SetParam)
		respond: (values: Record<string, string> | null) => void;
	} | null>(null);
	let dialog = $state<DialogResult | null>(null);
	// The page the result opens afterwards (open_page: the order a quote became), after its
	// message box
	let pendingOpen: string | null = null;

	function closeDialog() {
		dialog = null;
		openPending();
	}
	function openPending() {
		const path = pendingOpen;
		pendingOpen = null;
		if (path) goto(path);
	}

	/**
	 * Run a run_object: "codeunit:455", "report:93", a function "table:X.F(0)" — with the
	 * record (a card's record). quiet (AssistEdit): no progress window and no "completed"
	 * message, only the pages it opens and its errors. Returns the result's data (an AssistEdit
	 * function's changed record is data.record).
	 */
	export async function run(
		runObject: string,
		record: Record<string, unknown>,
		opts: { quiet?: boolean } = {}
	): Promise<Record<string, unknown> | undefined> {
		const [objectType, rest] = runObject.split(':');
		const isFunction = /^[a-z]+:[^.(]+\.[A-Za-z_]\w*(\(.*\))?$/.test(runObject);
		const isReport = objectType === 'report';
		const id = isFunction ? 1 : parseInt(rest ?? '', 10);
		if (!isFunction && (!['codeunit', 'report'].includes(objectType) || isNaN(id) || id <= 0)) {
			toast.error(t(ERR.UNKNOWN_OBJECT_TYPE, objectType));
			return;
		}

		const quiet = opts.quiet === true;
		let resultData: Record<string, unknown> | undefined;
		progressOpen = !quiet;
		progressTitle = t(MSG.PROCESSING);
		progressValue = 0;
		progressMessage = '';
		progressError = '';
		progressErrorDetails = null;
		confirmMode = false;
		inputMode = false;
		let refresh = false;
		try {
			const result = await startJob(
				id,
				record,
				{
					onProgress: (event) => {
						confirmMode = false;
						inputMode = false;
						progressValue = event.value;
						if (event.message) progressMessage = event.message;
					},
					onComplete: (event) => {
						confirmMode = false;
						inputMode = false;
						progressValue = 100;
						if (event.message) progressMessage = event.message;
						if (event.data?.refresh) refresh = true;
						resultData = event.data as Record<string, unknown> | undefined;
					},
					onError: (err, details) => {
						confirmMode = false;
						inputMode = false;
						progressError = err;
						progressErrorDetails = details ?? null;
					},
					onConfirm: (event, respond) => {
						progressOpen = true; // also a quiet run shows its questions
						confirmMode = true;
						confirmMessage = event.message;
						confirmCallback = (response: boolean) => {
							confirmMode = false;
							respond(response);
						};
					},
					onRunPage: (event, respond) => {
						const data = event.data ?? {};
						runPage = {
							pageId: Number(data.page_id),
							filters: (data.filters as import('#lib/types/api.js').TableFilter[]) ?? [],
							select: (data.select as string) || undefined,
							lookupMode: data.lookup_mode === true,
							flowFilters: (data.flow_filters as import('#lib/types/api.js').TableFilter[]) ?? [],
							fixedFilters: (data.fixed_filters as import('#lib/types/api.js').FixedFilter[]) ?? [],
							params: (data.params as Record<string, string>) ?? undefined,
							respond
						};
					},
					onInputRequest: (event, respond) => {
						progressOpen = true;
						inputMode = true;
						inputFields = (event.data?.fields as typeof inputFields) || [];
						inputDataItems = (event.data?.data_items as RequestDataItem[]) || [];
						optionsCaption = (event.data?.options_caption as string) || '';
						printed = event.data?.printed === true;
						defaultOutput = (event.data?.default_output as string) || 'preview';
						if (event.message) progressTitle = event.message;
						inputCallback = (values: Record<string, string> | null) => {
							inputMode = false;
							inputFields = [];
							respond(values);
						};
					},
					onSyncResult: (syncResult) => {
						progressOpen = false;
						refresh = !!syncResult.refresh;
						resultData = syncResult.data;
						if (syncResult.success && quiet) {
							// quiet: no message for a plain success
						} else if (syncResult.success) {
							if (syncResult.dialog) dialog = syncResult.dialog;
							else toast.success(syncResult.message || t(MSG.CODEUNIT_SUCCESS));
						} else {
							// an error stays in the dialog until the user closes it (Close or Esc)
							progressError = syncResult.message || t(ERR.CODEUNIT_FAILED);
							progressOpen = true;
						}
					}
				},
				undefined,
				isFunction ? 'function' : isReport ? 'report' : 'codeunit',
				isFunction ? runObject : undefined
			);
			if (result && 'job_id' in result) {
				if (!quiet) {
					await new Promise((resolve) => setTimeout(resolve, 500));
					// The codeunit's closing message box (Message), else a plain notice
					const finalDialog = (result as { data?: Record<string, unknown> }).data?.dialog as DialogResult | undefined;
					if (!progressError && finalDialog) dialog = finalDialog;
					else if (!progressError && !printoutOf((result as { data?: Record<string, unknown> }).data))
						toast.success((result as { message?: string }).message || t(MSG.JOB_COMPLETED));
					refresh = true; // an async job may have changed anything
				}
				progressOpen = false;
			}
			const opens = openPagePath(resultData?.open_page);
			pendingOpen = opens;
			if (opens && !dialog) openPending();
			// a page that opens another record leaves this one (it may be gone: the quote); a quiet
			// run reports only a refresh it asked for (a field's OnAfterValidate changed the record)
			if (quiet && resultData?.refresh === true) refresh = true;
			if (!opens && (!quiet || refresh)) ondone?.(refresh);
			return resultData;
		} catch (err) {
			// every error stays in the dialog until the user closes it (Close or Esc) — a long job
			// may fail while nobody watches; one with details has Show Entries too
			if (!progressError) progressError = err instanceof Error ? err.message : t(ERR.CODEUNIT_FAILED);
			progressOpen = true;
		}
	}

	// closes the dialog of an error
	function closeError() {
		progressOpen = false;
		progressError = '';
		progressErrorDetails = null;
	}
</script>

<ProgressModal
	open={progressOpen}
	title={progressTitle}
	message={progressMessage}
	progress={progressValue}
	error={progressError}
	errorDetails={progressErrorDetails}
	onCloseError={closeError}
	confirmMode={confirmMode}
	confirmMessage={confirmMessage}
	onConfirmResponse={confirmCallback}
	inputMode={inputMode}
	{inputFields}
	{inputDataItems}
	{optionsCaption}
	{printed}
	{defaultOutput}
	onInputResponse={inputCallback}
/>

<!-- A page the codeunit opened (RunModal) -->
{#if runPage}
	{@const request = runPage}
	<Modal open={true} size="expanded">
		<div class="run-page">
			<PageFrames>
				<PageRenderer
					pageid={request.pageId}
					embedded={true}
					initialFilters={request.filters}
					initialSelect={request.select}
					lookupMode={request.lookupMode}
					initialFlowFilters={request.flowFilters}
					fixedFilters={request.fixedFilters}
					openParams={request.params}
					onclose={(action, key, _record, row) => {
						// respond first: {@const request} follows runPage, which is cleared next
						const respond = request.respond;
						respond(action === 'Cancel' ? null : { action, key: key ?? '', row: row ?? '' });
						runPage = null;
					}}
				/>
			</PageFrames>
		</div>
	</Modal>
{/if}

<!-- The result's message box (Esc closes it) -->
{#if dialog}
	{@const d = dialog}
	<Modal open={true} onclose={closeDialog}>
		<div class="p-6">
			<h3 class="text-lg font-semibold text-gray-900 dark:text-white">{d.title}</h3>
			<p class="mt-2 whitespace-pre-line text-gray-600 select-text [overflow-wrap:anywhere] dark:text-gray-300" class:text-red-600={d.type === 'error'}>{d.message}</p>
			<div class="mt-6 flex justify-end">
				<button
					class="px-4 py-2 bg-blue-600 text-white rounded-md hover:bg-blue-700 focus:outline-hidden focus:ring-2 focus:ring-blue-500"
					onclick={closeDialog}
				>
					{t(BTN.OK)}
				</button>
			</div>
		</div>
	</Modal>
{/if}

<style>
	.run-page {
		height: 75vh;
		display: flex;
		flex-direction: column;
	}
</style>
