<script lang="ts">
  import { ScheduleXCalendar } from "@schedule-x/svelte";
  import {
    type CalendarApp,
    createCalendar,
    createViewDay,
    createViewList,
    createViewWeek,
    viewWeek,
    type PluginBase,
    type CalendarEventExternal,
  } from "@schedule-x/calendar";
  import { createCurrentTimePlugin } from "@schedule-x/current-time";
  import { createScrollControllerPlugin } from "@schedule-x/scroll-controller";
  import { createEventModalPlugin } from "@schedule-x/event-modal";
  import { createCalendarControlsPlugin } from "@schedule-x/calendar-controls";
  import { onMount } from "svelte";
  import { Skeleton } from "$lib/components/ui/skeleton";
  import { mode } from "mode-watcher";
  import TimeGridEvent from "./components/grid/TimeGridEvent.svelte";
  import WeekGridDate from "./components/grid/WeekGridDate.svelte";
  import HeaderContent from "./components/header/HeaderContent.svelte";
  import EventModal from "./components/modal/EventModal.svelte";
  import { APP_TIMEZONE } from "$lib/utils/datetime";
  import { calendarStatusCategoriesCSS } from "./config";

  let {
    calendarApp = $bindable(),
    plugins,
    bookings,
  }: {
    calendarApp: CalendarApp | undefined;
    bookings: CalendarEventExternal[];
    plugins?: Array<PluginBase<string>>;
  } = $props();

  const now = Temporal.Now.zonedDateTimeISO(APP_TIMEZONE);

  $effect(() => {
    if (calendarApp) {
      calendarApp.setTheme(mode.current === "dark" ? "dark" : "light");
    }
  });

  onMount(() => {
    calendarApp = createCalendar({
      views: [createViewDay(), createViewWeek(), createViewList()],
      plugins: (plugins ?? []).concat([
        createCurrentTimePlugin(),
        createScrollControllerPlugin({
          initialScroll: now
            .toPlainTime()
            .with({
              hour: Math.max(
                Temporal.Now.plainTimeISO(APP_TIMEZONE).hour - 2,
                0,
              ),
            })
            .round({ smallestUnit: "hour" })
            .toString({ smallestUnit: "minute" }),
        }),
        createEventModalPlugin(),
        createCalendarControlsPlugin(),
      ]),
      isDark: mode.current === "dark",
      locale: "sv-SE",
      timezone: APP_TIMEZONE,
      defaultView: viewWeek.name,
      showWeekNumbers: true,
      calendars: calendarStatusCategoriesCSS,
      weekOptions: {
        gridHeight: 900,
      },
      events: bookings,
    });

    // schedule-x renders its own Preact tree and runs plugin timers, none of
    // which Svelte knows about; without this they outlive the page and try
    // to render custom components into elements that are gone.
    return () => calendarApp?.destroy();
  });
</script>

{#if !calendarApp}
  <Skeleton class="sx-svelte-calendar-wrapper" />
{:else}
  <ScheduleXCalendar
    {calendarApp}
    timeGridEvent={TimeGridEvent}
    weekGridDate={WeekGridDate}
    headerContent={HeaderContent}
    eventModal={EventModal}
  />
{/if}
