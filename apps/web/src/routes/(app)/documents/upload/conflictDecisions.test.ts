import { describe, expect, it } from "vitest";
import { applyConflictAction, type ConflictState } from "./conflictDecisions";

const state = (overrides: Partial<ConflictState> = {}): ConflictState => ({
  queue: ["a", "b", "c"],
  index: 0,
  overwrite: [],
  skip: [],
  ...overrides,
});

describe("applyConflictAction", () => {
  it("overwrites the current file and moves to the next", () => {
    expect(applyConflictAction(state(), "yes")).toEqual({
      done: false,
      state: {
        queue: ["a", "b", "c"],
        index: 1,
        overwrite: ["a"],
        skip: [],
      },
    });
  });

  it("skips the current file and moves to the next", () => {
    expect(applyConflictAction(state(), "no")).toEqual({
      done: false,
      state: {
        queue: ["a", "b", "c"],
        index: 1,
        overwrite: [],
        skip: ["a"],
      },
    });
  });

  it("keeps earlier decisions when answering the next conflict", () => {
    const result = applyConflictAction(
      state({ index: 1, overwrite: ["a"] }),
      "no",
    );

    expect(result).toEqual({
      done: false,
      state: {
        queue: ["a", "b", "c"],
        index: 2,
        overwrite: ["a"],
        skip: ["b"],
      },
    });
  });

  it("overwrites all remaining files with yes to all", () => {
    const result = applyConflictAction(
      state({ index: 1, overwrite: ["a"] }),
      "yesAll",
    );

    expect(result).toEqual({
      done: true,
      decision: { overwrite: ["a", "b", "c"], skip: [] },
    });
  });

  it("returns null when the user cancels", () => {
    expect(applyConflictAction(state(), "cancel")).toEqual({
      done: true,
      decision: null,
    });
  });

  it("finishes after the last conflict", () => {
    const result = applyConflictAction(
      state({ index: 2, overwrite: ["a"], skip: ["b"] }),
      "yes",
    );

    expect(result).toEqual({
      done: true,
      decision: { overwrite: ["a", "c"], skip: ["b"] },
    });
  });

  it("finishes an empty queue without asking", () => {
    expect(applyConflictAction(state({ queue: [], index: 0 }), "yes")).toEqual({
      done: true,
      decision: { overwrite: [], skip: [] },
    });
  });
});
