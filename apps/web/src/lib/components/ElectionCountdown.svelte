<script lang="ts">
  import * as m from "$paraglide/messages";
  import { Progress } from "$lib/components/ui/progress";
  import { MS_PER_DAY, MS_PER_WEEK, toAppTime } from "$lib/utils/datetime";
  import dayjs from "dayjs";
  import duration from "dayjs/plugin/duration";
  import { onMount } from "svelte";

  dayjs.extend(duration);

  let {
    expiresAt,
    compact = false,
  }: { expiresAt: Date | string; compact?: boolean } = $props();

  let now = $state(Date.now());
  onMount(() => {
    const tick = setInterval(() => (now = Date.now()), 1000);
    return () => clearInterval(tick);
  });

  const closesAt = $derived(toAppTime(expiresAt));
  const msLeft = $derived(Math.max(0, new Date(expiresAt).getTime() - now));
  const closingSoon = $derived(msLeft < MS_PER_DAY);
  const remainingTime = $derived(dayjs.duration(msLeft));

  // Cube root of the week left: full a week out, about half with a day to go,
  // empty exactly at the deadline, so the bar still drains in the final hours.
  const percent = $derived(
    Math.min(1, (msLeft / MS_PER_WEEK) ** (1 / 3)) * 100,
  );

  type Message = (inputs: { count: number }) => string;

  const remainingTimeLabel = $derived.by(() => {
    const units: Array<[number, Message, Message]> = [
      [remainingTime.asYears(), m.elections_leftYear, m.elections_leftYears],
      [remainingTime.asMonths(), m.elections_leftMonth, m.elections_leftMonths],
      [remainingTime.asWeeks(), m.elections_leftWeek, m.elections_leftWeeks],
      [remainingTime.asDays(), m.elections_leftDay, m.elections_leftDays],
      [remainingTime.asHours(), m.elections_leftHour, m.elections_leftHours],
      [
        remainingTime.asMinutes(),
        m.elections_leftMinute,
        m.elections_leftMinutes,
      ],
      [
        remainingTime.asSeconds(),
        m.elections_leftSecond,
        m.elections_leftSeconds,
      ],
    ];
    const [amount, one, many] =
      units.find(([value]) => Math.floor(value) >= 1) ?? units[6]!;
    const count = Math.floor(amount);
    return (count === 1 ? one : many)({ count });
  });
  const closesAtLabel = $derived(
    m.elections_closesAt({
      date: closesAt.format("YYYY-MM-DD"),
      time: closesAt.format("HH:mm"),
    }),
  );
</script>

<div>
  {#if compact}
    <p class="text-center text-[13px] leading-tight">
      {m.elections_close()}<br />{closesAtLabel}
    </p>
  {:else}
    <p
      class="text-center text-[13px] leading-none tracking-tight whitespace-nowrap"
    >
      {m.elections_close()}
      {closesAtLabel}
    </p>
  {/if}
  <div class="mt-2 flex items-center gap-2">
    <Progress
      value={percent}
      class="bg-border [&_[data-slot=progress-indicator]]:bg-primary h-1.5 flex-1 [&_[data-slot=progress-indicator]]:rounded-full [&_[data-slot=progress-indicator]]:transition-transform [&_[data-slot=progress-indicator]]:duration-1000 [&_[data-slot=progress-indicator]]:ease-linear {closingSoon
        ? 'election-countdown-soon'
        : ''}"
    />
    <b
      class="text-primary text-sm leading-none font-semibold whitespace-nowrap"
    >
      {remainingTimeLabel}
    </b>
  </div>
</div>

<style>
  /* Urgency colour between the theme pink and the lilac (#9966cc, lila-600). */
  :global(.election-countdown-soon [data-slot="progress-indicator"]) {
    animation: countdown-pulse 1.2s ease-in-out infinite;
  }

  @keyframes countdown-pulse {
    50% {
      background-color: var(--color-lila-600);
    }
  }

  @media (prefers-reduced-motion: reduce) {
    :global(.election-countdown-soon [data-slot="progress-indicator"]) {
      animation: none;
    }
  }
</style>
