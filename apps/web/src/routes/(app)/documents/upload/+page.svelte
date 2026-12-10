<script lang="ts">
  import { PUBLIC_GO_BACKEND_URL } from "$env/static/public";
  import { api } from "$lib/api/client";
  import type { components } from "$lib/api/schema";
  import { getLocale } from "$paraglide/runtime";
  import { type SuperForm, fileProxy } from "sveltekit-superforms/client";
  import { superForm, toastFormMessage } from "$lib/utils/client/superForms";
  import type { PageData } from "./$types";
  import * as m from "$paraglide/messages";
  import { typeToPath } from "./helpers";
  import SetPageTitle from "$lib/components/nav/SetPageTitle.svelte";
  import { zod4Client } from "sveltekit-superforms/adapters";
  import { uploadSchema, type UploadSchema } from "./types";
  import {
    applyConflictAction,
    type ConflictAction,
    type ConflictDecision,
  } from "./conflictDecisions";
  import Label from "$lib/components/ui/label/label.svelte";
  import Input from "$lib/components/ui/input/input.svelte";
  import Button from "$lib/components/ui/button/button.svelte";
  import * as Select from "$lib/components/ui/select";
  import * as AlertDialog from "$lib/components/ui/alert-dialog";
  import { Progress } from "$lib/components/ui/progress";

  let { data }: { data: PageData } = $props();

  // svelte-ignore state_referenced_locally
  const { form, constraints, errors, enhance } = superForm(data.form, {
    onResult: ({ result }) => {
      toastFormMessage(result);
      if (result.type === "success" && fileInput) {
        // On successful upload, set files to undefined and clear the filename
        // year and meeting is still kept as to easily upload more files for the same meeting
        fileInput.value = "";
      }
    },
    resetForm: false,
    validators: zod4Client(uploadSchema),
  }) as SuperForm<UploadSchema>;
  const file = $derived(fileProxy(form, "file"));
  let fileInput: HTMLInputElement | null = $state(null);

  let pathInfo = $derived(typeToPath[$form.type]);
  let fileErrors = $derived($errors.file as string | string[] | undefined);

  let meetingPlaceholder = $derived.by(() => {
    switch ($form.type) {
      case "requirement":
        return "Øverphøs, Aktivitetsansvarig...";
      case "srd":
        return "SRD67";
      default:
        return "S18, HTM1, VTM-extra...";
    }
  });

  const documentTypes = [
    { value: "meeting", label: m.documents_boardGuildMeetings() },
    { value: "srd", label: m.documents_srdMeetings() },
    { value: "requirement", label: m.documents_requirementProfiles() },
  ];
  const bulkTypes = documentTypes.filter(
    ({ value }) => value !== "requirement",
  );

  let bulkType = $state<"meeting" | "srd">("meeting");
  let bulkYear = $state(new Date().getFullYear());
  let bulkFileList: FileList | undefined = $state();
  let bulkFileInput: HTMLInputElement | null = $state(null);
  // Go leaves out OS and editor files, checks the paths and works out the
  // meeting and groups; the page only shows what it says.
  let bulkFiles = $derived(Array.from(bulkFileList ?? []));
  let bulkPaths = $derived(bulkFiles.map((file) => file.webkitRelativePath));
  let bulkBusy = $state(false);
  let bulkProgress = $state<number | null>(null);
  let bulkProcessing = $state(false);
  let bulkError: string | null = $state(null);

  type BulkUploadResult = {
    uploaded: number;
    skipped: string[];
    failed: Array<{ name: string; error: string }>;
    warning?: string;
  };
  let bulkResult = $state<BulkUploadResult | null>(null);

  type BulkCheck = components["schemas"]["MeetingBulkConflicts"];
  type BulkPreview = { check: BulkCheck } | { error: string };

  const checkBulk = () =>
    api.POST("/meeting-documents/bulk/conflicts", {
      body: {
        type: bulkType,
        year: bulkYear,
        paths: bulkPaths,
        sizes: bulkFiles.map((file) => file.size),
      },
    });

  let bulkPreview = $state<BulkPreview | null>(null);
  $effect(() => {
    if (bulkPaths.length === 0) {
      bulkPreview = null;
      return;
    }
    let stale = false;
    void checkBulk().then(
      (res) => {
        if (stale) return;
        bulkPreview = res.error
          ? {
              error: res.error.detail ?? m.documents_bulk_errors_uploadFailed(),
            }
          : { check: res.data };
      },
      () => {
        if (!stale)
          bulkPreview = { error: m.documents_bulk_errors_uploadFailed() };
      },
    );
    return () => {
      stale = true;
    };
  });

  let bulkGroups = $derived(
    bulkPreview && "check" in bulkPreview ? bulkPreview.check.groups : [],
  );

  let conflictOpen = $state(false);
  let conflictQueue = $state<string[]>([]);
  let conflictIndex = $state(0);
  let conflictOverwrite = $state<string[]>([]);
  let conflictSkip = $state<string[]>([]);
  let conflictResolver: ((decision: ConflictDecision | null) => void) | null =
    null;
  let currentConflict = $derived(conflictQueue[conflictIndex] ?? "");

  const askConflicts = (paths: string[]) =>
    new Promise<ConflictDecision | null>((resolve) => {
      conflictQueue = paths;
      conflictIndex = 0;
      conflictOverwrite = [];
      conflictSkip = [];
      conflictResolver = resolve;
      conflictOpen = true;
    });

  const finishConflicts = (decision: ConflictDecision | null) => {
    const resolve = conflictResolver;
    conflictResolver = null;
    conflictOpen = false;
    resolve?.(decision);
  };

  const answerConflict = (action: ConflictAction) => {
    if (!conflictOpen) return;
    const step = applyConflictAction(
      {
        queue: conflictQueue,
        index: conflictIndex,
        overwrite: conflictOverwrite,
        skip: conflictSkip,
      },
      action,
    );
    if (step.done) return finishConflicts(step.decision);
    conflictIndex = step.state.index;
    conflictOverwrite = step.state.overwrite;
    conflictSkip = step.state.skip;
  };

  const handleConflictOpenChange = (open: boolean) => {
    if (!open && conflictResolver) finishConflicts(null);
  };

  const resetBulkProgress = () => {
    bulkProgress = null;
    bulkProcessing = false;
  };

  const clearBulkSelection = () => {
    if (bulkFileInput) bulkFileInput.value = "";
    bulkFileList = undefined;
    bulkError = null;
    bulkResult = null;
    resetBulkProgress();
  };

  const toResult = (
    result: components["schemas"]["MeetingBulkUploadResult"],
  ): BulkUploadResult => ({
    uploaded: result.uploaded,
    skipped: result.skipped,
    failed: result.failed.map(({ path, reason }) => ({
      name: path,
      error:
        reason === "exists"
          ? m.documents_bulk_errors_exists()
          : m.documents_bulk_errors_uploadFailed(),
    })),
    warning: result.groupsNotSaved
      ? m.documents_bulk_errors_groupNotSaved()
      : undefined,
  });

  // Straight to Go, with XMLHttpRequest rather than fetch for the upload's
  // progress.
  const sendBulk = (formData: FormData) => {
    const xhr = new XMLHttpRequest();
    xhr.open("POST", `${PUBLIC_GO_BACKEND_URL}/meeting-documents/bulk`);
    xhr.withCredentials = true;
    xhr.setRequestHeader("Accept-Language", getLocale());
    xhr.upload.onprogress = (event) => {
      if (event.lengthComputable && event.total > 0) {
        bulkProgress = Math.round((event.loaded / event.total) * 100);
      }
    };
    xhr.upload.onload = () => {
      bulkProgress = 100;
      bulkProcessing = true;
    };
    xhr.onload = () => {
      bulkBusy = false;
      resetBulkProgress();
      if (xhr.status === 413) {
        bulkError = m.documents_bulk_errors_tooLarge();
        return;
      }
      try {
        const body = JSON.parse(xhr.responseText);
        if (xhr.status >= 200 && xhr.status < 300) {
          bulkResult = toResult(body);
          bulkError = null;
          if (bulkResult.failed.length === 0) clearBulkFiles();
        } else {
          bulkError = body?.detail ?? m.documents_bulk_errors_uploadFailed();
        }
      } catch {
        bulkError = m.documents_bulk_errors_uploadFailed();
      }
    };
    xhr.onerror = () => {
      bulkBusy = false;
      resetBulkProgress();
      bulkError = m.documents_bulk_errors_uploadFailed();
    };
    xhr.onabort = xhr.onerror;
    xhr.send(formData);
  };

  const clearBulkFiles = () => {
    if (bulkFileInput) bulkFileInput.value = "";
    bulkFileList = undefined;
  };

  const submitBulk = async (event: SubmitEvent) => {
    event.preventDefault();
    if (bulkBusy) return;

    if (!bulkPreview || "error" in bulkPreview) {
      bulkError = bulkPreview?.error ?? m.documents_bulk_errors_noFiles();
      return;
    }

    // Capture the files before bulkBusy disables the file input.
    const files = bulkFiles;
    const paths = bulkPaths;
    const formData = new FormData();
    formData.set("type", bulkType);
    formData.set("year", String(bulkYear));
    for (const path of paths) formData.append("paths", path);
    for (const file of files) formData.append("files", file);

    bulkBusy = true;
    bulkError = null;
    bulkResult = null;
    bulkProgress = 0;
    bulkProcessing = false;

    let decision: ConflictDecision | null = null;
    try {
      // Checked again right before uploading, in case files were added.
      const res = await checkBulk();
      if (res.error) {
        bulkError = res.error.detail ?? m.documents_bulk_errors_uploadFailed();
        bulkBusy = false;
        resetBulkProgress();
        return;
      }
      if (res.data.conflicts.length > 0) {
        decision = await askConflicts(res.data.conflicts);
        if (!decision) {
          bulkBusy = false;
          resetBulkProgress();
          return;
        }
      }
    } catch {
      bulkError = m.documents_bulk_errors_uploadFailed();
      bulkBusy = false;
      resetBulkProgress();
      return;
    }

    for (const path of decision?.overwrite ?? [])
      formData.append("overwrite", path);
    for (const path of decision?.skip ?? []) formData.append("skip", path);
    sendBulk(formData);
  };
</script>

<SetPageTitle title={m.documents_uploadDocument()} />

<div class="layout-container">
  <h2 class="mb-4">{m.documents_uploadDocument()}</h2>
  <form
    id="upload-file"
    class="flex flex-col items-stretch gap-4"
    method="POST"
    action="?/single"
    enctype="multipart/form-data"
    use:enhance
  >
    <div class="flex flex-row gap-4">
      <div class="flex flex-col gap-1.5">
        <Label>
          {m.documents_chooseDocumentType()}
        </Label>
        <Select.Root required type="single" name="type" bind:value={$form.type}>
          <Select.Trigger
            aria-invalid={!!$errors.type}
            aria-errormessage={$errors.type?.at(0)}
            class="min-w-64"
          >
            {documentTypes.find((t) => t.value === $form.type)?.label ??
              m.documents_chooseDocumentType()}
          </Select.Trigger>
          <Select.Content>
            <Select.Group>
              <Select.Label>{m.documents_documentType()}</Select.Label>
              {#each documentTypes as type (type.value)}
                <Select.Item value={type.value} label={type.label}>
                  {type.label}
                </Select.Item>
              {/each}
            </Select.Group>
          </Select.Content>
        </Select.Root>
      </div>

      <div class="flex w-full flex-col gap-1.5">
        <Label for="folder">
          {$form.type === "requirement"
            ? m.documents_guildMeetingOrCommittee()
            : m.documents_writeMeetingName()}
        </Label>

        <Input
          id="folder"
          name="folder"
          bind:value={$form.folder}
          type="text"
          list={$form.type === "requirement"
            ? "requirement-folders"
            : undefined}
          placeholder={$form.type === "requirement"
            ? m.documents_requirementFolderPlaceholder()
            : meetingPlaceholder}
          aria-invalid={!!$errors.folder}
          aria-errormessage={$errors.folder?.at(0)}
          {...$constraints.folder}
        />

        {#if $form.type === "requirement"}
          <datalist id="requirement-folders">
            {#each data.requirementFolders as folder (folder)}
              <option value={folder}></option>
            {/each}
          </datalist>
          <p class="text-muted-foreground mt-0 text-sm italic">
            {m.documents_requirementFolderInfo()}
          </p>
        {:else}
          <p class="text-muted-foreground mt-0 text-sm italic">
            {m.documents_uploadInfo()}
          </p>
        {/if}
      </div>
    </div>

    {#if $form.type !== "requirement"}
      <div class="flex flex-col gap-1.5">
        <Label for="group">
          {m.documents_group()}
        </Label>
        <Input
          id="group"
          name="group"
          bind:value={$form.group}
          type="text"
          placeholder={m.documents_groupPlaceholder()}
          aria-invalid={!!$errors.group}
          aria-errormessage={$errors.group?.at(0)}
          {...$constraints.group}
        />
        <p class="text-base-content/70 mt-0 text-sm italic">
          {m.documents_groupInfo()}
        </p>
      </div>
    {/if}

    <div class="flex flex-col gap-1.5">
      <Label for="file">
        {m.documents_uploadFile()}
      </Label>
      <Input
        bind:ref={fileInput}
        id="file"
        type="file"
        name="file"
        aria-invalid={!!$errors.file || !!fileErrors}
        aria-errormessage={fileErrors?.at(0) ?? $errors.file?.at(0)}
        bind:files={$file}
        oninput={(e) => {
          if (e.currentTarget.files) {
            $form.name =
              e.currentTarget.files
                ?.item(0)
                ?.name.replace(/_+/g, " ")
                .replace(/\..+$/, "") ?? "";
          }
        }}
        {...$constraints.file}
      />
      {#if $form.type === "requirement"}
        <p class="text-muted-foreground mt-0 text-sm italic">
          {m.documents_requirementBilingualInfo()}
        </p>
      {/if}
    </div>

    <div class="flex flex-col gap-1.5">
      <Label>
        {$form.type === "requirement"
          ? m.documents_writePositionName()
          : m.documents_fileName()}
      </Label>
      <Input
        id="name"
        name="name"
        aria-invalid={!!$errors.name}
        aria-errormessage={$errors.name?.at(0)}
        type="text"
        placeholder={$form.type !== "requirement"
          ? m.documents_filePlaceholder()
          : meetingPlaceholder}
        bind:value={$form.name}
        {...$constraints.name}
      />
    </div>

    <div class="flex flex-col gap-1.5">
      <Label for="year">{m.documents_pickMeetingYear()}</Label>
      <Input
        id="year"
        name="year"
        type="number"
        aria-invalid={!!$errors.year}
        aria-errormessage={$errors.year?.at(0)}
        bind:value={$form.year}
        {...$constraints.year}
      />
    </div>

    {#if $form.type && $form.folder && $form.name}
      <pre>{pathInfo.bucket}/{pathInfo.path(
          $form.year,
          $form.folder,
        )}/{$form.name}</pre>
    {/if}

    <div class="flex flex-row gap-2">
      <Button class="px-8" onclick={() => history.back()} variant="outline">
        {m.cancel()}
      </Button>
      <Button type="submit" class="block grow" form="upload-file">
        {m.documents_upload()}
      </Button>
    </div>
  </form>

  <section class="mt-10 border-t pt-6">
    <h3 class="text-lg font-semibold">{m.documents_bulkUpload()}</h3>
    <p class="text-muted-foreground mt-1 text-sm">
      {m.documents_bulkUploadDescription()}
    </p>

    <div
      class="bg-muted-background border-border mt-4 rounded-md border p-4 text-sm"
    >
      <pre
        class="overflow-x-auto font-mono text-xs leading-5">{`S27/                              ← ${m.documents_bulkExampleMeeting()}
├── Kallelse_S27.pdf              ← ${m.documents_bulkExampleDocument()}
├── Val av Caféfunkisar/          ← ${m.documents_bulkExampleItem()}
│   ├── Val_av_Caffunkisar.pdf
│   └── Bilaga_Cafefunkisar.pdf
└── Stadfästande av Aktuvalberedningen 2027/
    └── Stadfastande_av_Aktuvalberedningen_2027.pdf`}</pre>
      <p class="text-muted-foreground mt-3 text-xs">
        {m.documents_bulkLegend()}
      </p>
    </div>

    <form
      id="bulk-upload"
      class="mt-4 flex flex-col items-stretch gap-4"
      onsubmit={(event) => {
        void submitBulk(event);
      }}
    >
      <div class="flex flex-col gap-4 md:flex-row">
        <div class="flex flex-col gap-1.5">
          <Label>{m.documents_chooseDocumentType()}</Label>
          <Select.Root type="single" bind:value={bulkType} disabled={bulkBusy}>
            <Select.Trigger class="min-w-64">
              {bulkTypes.find(({ value }) => value === bulkType)?.label ??
                m.documents_chooseDocumentType()}
            </Select.Trigger>
            <Select.Content>
              <Select.Group>
                <Select.Label>{m.documents_documentType()}</Select.Label>
                {#each bulkTypes as type (type.value)}
                  <Select.Item value={type.value} label={type.label}>
                    {type.label}
                  </Select.Item>
                {/each}
              </Select.Group>
            </Select.Content>
          </Select.Root>
        </div>

        <div class="flex flex-col gap-1.5">
          <Label for="bulk-year">{m.documents_pickMeetingYear()}</Label>
          <Input
            id="bulk-year"
            name="year"
            type="number"
            bind:value={bulkYear}
            disabled={bulkBusy}
          />
        </div>
      </div>

      <div class="flex flex-col gap-1.5">
        <Label for="bulk-folder">{m.documents_bulkChooseFolder()}</Label>
        <Input
          bind:ref={bulkFileInput}
          id="bulk-folder"
          name="files"
          type="file"
          multiple
          webkitdirectory
          bind:files={bulkFileList}
          disabled={bulkBusy}
          onchange={() => {
            bulkError = null;
            bulkResult = null;
          }}
        />
        <p class="text-muted-foreground mt-0 text-sm italic">
          {m.documents_bulkFolderInfo()}
        </p>
      </div>

      {#if bulkPreview}
        {#if "error" in bulkPreview}
          <p class="text-destructive text-sm font-semibold">
            {bulkPreview.error}
          </p>
        {:else}
          <div
            class="bg-muted-background border-border flex flex-col gap-2 rounded-md border p-3 text-sm"
          >
            <div class="flex flex-wrap gap-x-6 gap-y-1">
              <span>
                <span class="text-muted-foreground">
                  {m.documents_bulkMeeting()}:
                </span>
                <strong>{bulkPreview.check.meeting}</strong>
              </span>
              <span>
                <span class="text-muted-foreground">
                  {m.documents_bulkDestination()}:
                </span>
                <span class="font-mono text-xs">
                  {typeToPath[bulkType].bucket}/{typeToPath[bulkType].path(
                    bulkYear,
                    bulkPreview.check.meeting,
                  )}
                </span>
              </span>
              <span>
                <span class="text-muted-foreground">
                  {m.documents_bulkItems()}:
                </span>
                <strong>{bulkGroups.length}</strong>
              </span>
              <span>
                <span class="text-muted-foreground">
                  {m.documents_bulkFileCount()}:
                </span>
                <strong>{bulkPreview.check.files}</strong>
              </span>
            </div>
            <details>
              <summary class="text-muted-foreground cursor-pointer text-xs">
                {m.documents_bulkShowFiles()}
              </summary>
              <ul class="mt-2 max-h-48 overflow-auto font-mono text-xs">
                {#each bulkPaths as path (path)}
                  <li>{path}</li>
                {/each}
              </ul>
            </details>
          </div>
        {/if}
      {/if}

      {#if bulkError}
        <p class="text-destructive text-sm font-semibold" role="alert">
          {bulkError}
        </p>
      {/if}

      {#if bulkBusy}
        <div class="flex flex-col gap-1">
          <Progress value={bulkProgress ?? 0} />
          <p class="text-muted-foreground text-xs">
            {bulkProcessing
              ? m.documents_bulkProcessing()
              : `${m.documents_bulkUploading()} ${bulkProgress ?? 0}%`}
          </p>
        </div>
      {/if}

      <div class="flex flex-row items-center gap-2">
        <Button
          type="button"
          variant="outline"
          onclick={clearBulkSelection}
          disabled={bulkFiles.length === 0 || bulkBusy}
        >
          {m.documents_bulkClear()}
        </Button>
        <Button
          type="submit"
          class="block grow"
          disabled={bulkBusy ||
            !bulkPreview ||
            "error" in (bulkPreview ?? {}) ||
            bulkFiles.length === 0}
        >
          {bulkBusy
            ? bulkProcessing
              ? m.documents_bulkProcessing()
              : m.documents_bulkUploading()
            : m.documents_bulkUploadButton()}
        </Button>
      </div>
    </form>

    {#if bulkResult}
      <div
        class="border-border mt-4 rounded-md border p-3 text-sm"
        role="status"
        aria-live="polite"
      >
        <p class="font-semibold">{m.documents_bulkResultTitle()}</p>
        <p class="mt-1">
          {m.documents_bulkSummary({
            uploaded: bulkResult.uploaded,
            skipped: bulkResult.skipped.length,
            failed: bulkResult.failed.length,
          })}
        </p>
        {#if bulkResult.warning}
          <p class="text-destructive mt-1">{bulkResult.warning}</p>
        {/if}
        {#if bulkResult.failed.length > 0}
          <p class="mt-3 font-semibold">{m.documents_bulkFailedTitle()}</p>
          <ul class="mt-1 flex flex-col gap-1">
            {#each bulkResult.failed as failure (failure.name)}
              <li>
                <span class="font-mono">{failure.name}</span>: {failure.error}
              </li>
            {/each}
          </ul>
        {/if}
      </div>
    {/if}
  </section>

  <AlertDialog.Root
    bind:open={conflictOpen}
    onOpenChange={handleConflictOpenChange}
  >
    <AlertDialog.Content>
      <AlertDialog.Header>
        <AlertDialog.Title>{m.documents_bulkConflictTitle()}</AlertDialog.Title>
        <AlertDialog.Description>
          {m.documents_bulkConflictQuestion({ name: currentConflict })}
          <span class="text-muted-foreground mt-2 block text-xs">
            {m.documents_bulkConflictProgress({
              current: conflictIndex + 1,
              total: conflictQueue.length,
            })}
          </span>
        </AlertDialog.Description>
      </AlertDialog.Header>
      <AlertDialog.Footer>
        <Button variant="outline" onclick={() => answerConflict("no")}>
          {m.documents_bulkConflictNo()}
        </Button>
        <Button variant="outline" onclick={() => answerConflict("cancel")}>
          {m.documents_bulkConflictCancel()}
        </Button>
        <Button variant="destructive" onclick={() => answerConflict("yesAll")}>
          {m.documents_bulkConflictYesAll()}
        </Button>
        <Button onclick={() => answerConflict("yes")}>
          {m.documents_bulkConflictYes()}
        </Button>
      </AlertDialog.Footer>
    </AlertDialog.Content>
  </AlertDialog.Root>
</div>
