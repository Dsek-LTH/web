import { describe, expect, it } from "vitest";
import { compareGuildMeetings, compareMeetingNumbers } from "./sorting";

describe("meeting sorting", () => {
  it("sorts meetings newest first", () => {
    const sort = (names: string[], compare: typeof compareGuildMeetings) =>
      names
        .map((name) => ({ name }))
        .sort(compare)
        .map((m) => m.name);

    expect(
      sort(
        ["vtm2-extra", "HTM2-extra", "htm1", "Htm-Val", "HTM2"],
        compareGuildMeetings,
      ),
    ).toEqual(["HTM2-extra", "HTM2", "Htm-Val", "htm1", "vtm2-extra"]);
    expect(
      sort(
        ["S9", "S11", "S10", "Möte 2", "SRD10", "SRD9"],
        compareMeetingNumbers,
      ),
    ).toEqual(["S11", "S10", "SRD10", "S9", "SRD9", "Möte 2"]);
  });
});
