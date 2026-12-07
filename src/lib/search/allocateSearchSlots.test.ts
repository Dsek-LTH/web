import { describe, expect, it } from "vitest";
import { allocateSearchSlots } from "./allocateSearchSlots";

describe("allocateSearchSlots", () => {
  it("gives unused slots to the other category", () => {
    const result = allocateSearchSlots(
      { members: 2, events: 20 },
      { order: ["members", "events"] },
    );

    expect(result.members).toBe(2);
    expect(result.events).toBe(10);
  });

  it("splits evenly when both categories are full", () => {
    const result = allocateSearchSlots(
      { members: 20, events: 20 },
      { order: ["members", "events"] },
    );

    expect(result.members).toBe(6);
    expect(result.events).toBe(6);
  });

  it("splits three categories evenly", () => {
    const result = allocateSearchSlots(
      { members: 20, events: 20, articles: 20 },
      { order: ["members", "events", "articles"] },
    );

    expect(result.members).toBe(4);
    expect(result.events).toBe(4);
    expect(result.articles).toBe(4);
  });

  it("splits four categories evenly", () => {
    const result = allocateSearchSlots(
      { members: 20, events: 20, articles: 20, songs: 20 },
      { order: ["members", "events", "articles", "songs"] },
    );

    expect(result.members).toBe(3);
    expect(result.events).toBe(3);
    expect(result.articles).toBe(3);
    expect(result.songs).toBe(3);
  });

  it("uses the display order for remainder slots", () => {
    const result = allocateSearchSlots(
      {
        members: 20,
        events: 20,
        articles: 20,
        songs: 20,
        committees: 20,
      },
      {
        order: ["members", "events", "articles", "songs", "committees"],
      },
    );

    expect(result.members).toBe(3);
    expect(result.events).toBe(3);
    expect(result.articles).toBe(2);
    expect(result.songs).toBe(2);
    expect(result.committees).toBe(2);
  });

  it("ignores categories without results", () => {
    const result = allocateSearchSlots(
      { members: 0, events: 20 },
      { order: ["members", "events"] },
    );

    expect(result.members).toBe(0);
    expect(result.events).toBe(12);
  });

  it("does not invent results when fewer than the pool size exist", () => {
    const result = allocateSearchSlots(
      { members: 2, events: 3 },
      { order: ["members", "events"] },
    );

    expect(result.members).toBe(2);
    expect(result.events).toBe(3);
  });

  it("redistributes a partially filled category's remainder", () => {
    const result = allocateSearchSlots(
      { members: 1, events: 20, articles: 20 },
      { order: ["members", "events", "articles"] },
    );

    expect(result.members).toBe(1);
    expect(result.events).toBe(6);
    expect(result.articles).toBe(5);
  });

  it("returns an empty allocation for no counts", () => {
    const result = allocateSearchSlots({});

    expect(Object.values(result).every((count) => count === 0)).toBe(true);
  });

  it("never allocates more than a category has", () => {
    const counts = {
      members: 4,
      events: 1,
      articles: 7,
      songs: 2,
    } as const;
    const result = allocateSearchSlots(counts, {
      order: ["members", "events", "articles", "songs"],
    });

    for (const [index, count] of Object.entries(counts)) {
      expect(result[index as keyof typeof counts]).toBeLessThanOrEqual(count);
    }
  });
});
