<script lang="ts">
  import { Checkbox } from "$lib/components/ui/checkbox/index";
  import { Checkbox as CheckboxPrimitive } from "bits-ui";
  import { Label } from "$lib/components/ui/label/index.js";
  import type { WithoutChildrenOrChild } from "$lib/utils";
  import { Label as LabelPrimitive } from "bits-ui";
  import type { HTMLInputAttributes } from "svelte/elements";

  /* eslint svelte/no-useless-mustaches: ["error", { "ignoreStringEscape": true }]
  ----
  Svelte doesn't seem to like &#32 so this is required to be able to get a space without
  doing expensive tricks */

  let {
    title,
    description = "",
    checked = $bindable(false),
    value,
    indeterminate = $bindable(false),
    group = $bindable(),
    class: ClassName,
    ...restProps
  }: WithoutChildrenOrChild<CheckboxPrimitive.RootProps> &
    HTMLInputAttributes &
    LabelPrimitive.RootProps & {
      title: string;
      description?: string;
      value: string;
    } = $props();

  let titleElem: HTMLElement | undefined = $state();
  let tooWide = $state<boolean[]>([]);
  let words = $derived(title.split(" "));

  $effect(() => {
    if (!titleElem) return;
    const el = titleElem;
    const currentWords = words;
    const ctx = document.createElement("canvas").getContext("2d");
    if (!ctx) return;

    const measure = () => {
      const cs = getComputedStyle(el);
      ctx.font = `${cs.fontStyle} ${cs.fontWeight} ${cs.fontSize} ${cs.fontFamily}`;
      tooWide = currentWords.map(
        (w) => ctx.measureText(w).width > el.clientWidth,
      );
    };

    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => ro.disconnect();
  });

  $effect(() => {
    if (group && value) {
      checked = group.includes(value);
    }
  });

  function handleCheckedChange(newChecked: boolean) {
    checked = newChecked;
    if (!group) return;

    if (newChecked) {
      if (!group.includes(value)) {
        group = [...group, value];
      }
    } else {
      group = group.filter((v: string) => v !== value);
    }
  }
</script>

<Label
  class={[
    "group hover:bg-accent/50 text-2xs has-[[aria-checked=true]]:border-rosa-background has-[[aria-checked=true]]:bg-rosa-50 dark:has-[[aria-checked=true]]:bg-rosa-950 has-[[aria-checked=true]]:text-rosa-background flex w-full cursor-pointer flex-row justify-between rounded-md border p-3",
    ClassName,
  ]}
  onclick={() => handleCheckedChange(!checked)}
>
  <div
    class=" flex flex-col justify-center gap-0.5 p-0.5 text-left font-normal"
  >
    <p
      bind:this={titleElem}
      class="font-sm break-word mt-0 text-sm leading-none font-semibold"
    >
      {#each words as word, i (i)}
        <span class={tooWide[i] ? "break-words hyphens-auto" : ""}>{word}</span
        >{"\x20"}
      {/each}
    </p>
    <p
      class="text-muted-foreground group-has-[[aria-checked=true]]:text-rosa-background mt-0 text-sm"
    >
      {description}
    </p>
  </div>
  <div class="flex flex-col justify-center">
    <Checkbox
      bind:checked
      bind:indeterminate
      class="data-[state=checked]:bg-rosa-background data-[state=checked]:border-rosa-background dark:data-[state=checked]:text-rosa-950 data-[state=checked]:text-white"
      {...restProps}
    />
    <input type="checkbox" hidden {value} {checked} bind:group />
  </div>
</Label>
