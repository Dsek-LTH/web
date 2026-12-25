import { render } from "svelte/server";
import { expect, test } from "vitest";
import HomeCalendar from "./HomeCalendar.svelte";

const event = (title: string, isCancelled: boolean | null) => {
  const now = new Date();
  return {
    id: title,
    slug: title,
    title,
    startDate: now,
    endDate: now,
    isCancelled,
  };
};

// Every place the title is shown: the narrow and the wide grid.
const titleClasses = (body: string, title: string) =>
  [...body.matchAll(/<div class="([^"]*)">([^<]*)<\/div>/g)]
    .filter(([, , text]) => text!.trim() === title)
    .map(([, classes]) => classes!.split(/\s+/));

test("strikes through the titles of cancelled events only", () => {
  const { body } = render(HomeCalendar, {
    props: {
      events: [
        event("cancelled", true),
        event("planned", false),
        event("unknown", null),
      ],
    },
  });

  const struck = (title: string) =>
    titleClasses(body, title).map((classes) =>
      classes.includes("line-through"),
    );
  expect(struck("cancelled")).toEqual([true, true]);
  expect(struck("planned")).toEqual([false, false]);
  expect(struck("unknown")).toEqual([false, false]);
});
