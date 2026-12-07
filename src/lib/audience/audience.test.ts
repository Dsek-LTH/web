import { describe, expect, test } from "vitest";
import {
  AUDIENCE_VALUES,
  audienceWhere,
  canUseAudience,
  readableAudiences,
  selectableAudiences,
} from "./audience";

const loggedOut = { roles: ["*"] };
const member = { roles: ["*", "_"] };
const board = { roles: ["*", "_", "dsek", "dsek.styr"] };
const dchip = { roles: ["*", "_", "dchip", "dchip.ordf"] };
const both = { roles: ["*", "_", "dsek.styr", "dchip"] };

describe("readableAudiences", () => {
  test("signed out and undefined users only get the open audiences", () => {
    expect(readableAudiences(loggedOut)).toEqual(["PUBLIC", "NOLLNING"]);
    expect(readableAudiences(undefined)).toEqual(["PUBLIC", "NOLLNING"]);
    expect(readableAudiences(member)).toEqual(["PUBLIC", "NOLLNING"]);
  });

  test("board members can read BOARD", () => {
    expect(readableAudiences(board)).toEqual(["PUBLIC", "NOLLNING", "BOARD"]);
  });

  test("D-Chip position holders can read DCHIP", () => {
    expect(readableAudiences(dchip)).toEqual(["PUBLIC", "NOLLNING", "DCHIP"]);
  });

  test("roles add up", () => {
    expect(readableAudiences(both)).toEqual([
      "PUBLIC",
      "NOLLNING",
      "BOARD",
      "DCHIP",
    ]);
  });

  test("a user without the wildcard role gets nothing open", () => {
    expect(readableAudiences({ roles: [] })).toEqual([]);
  });
});

describe("audienceWhere", () => {
  test("main site hides nollning and restricted audiences by default", () => {
    expect(audienceWhere("main", loggedOut)).toEqual({
      audience: { in: ["PUBLIC"] },
    });
  });

  test("main site adds restricted audiences the user can read", () => {
    expect(audienceWhere("main", board)).toEqual({
      audience: { in: ["PUBLIC", "BOARD"] },
    });
    expect(audienceWhere("main", both)).toEqual({
      audience: { in: ["PUBLIC", "BOARD", "DCHIP"] },
    });
  });

  test("nollning site only lists NOLLNING, whoever is looking", () => {
    expect(audienceWhere("nollning", loggedOut)).toEqual({
      audience: { in: ["NOLLNING"] },
    });
    expect(audienceWhere("nollning", board)).toEqual({
      audience: { in: ["NOLLNING"] },
    });
  });

  test("any returns everything the user can read", () => {
    expect(audienceWhere("any", loggedOut)).toEqual({
      audience: { in: ["PUBLIC", "NOLLNING"] },
    });
    expect(audienceWhere("any", board)).toEqual({
      audience: { in: ["PUBLIC", "NOLLNING", "BOARD"] },
    });
  });

  test("a user who can read nothing matches nothing", () => {
    expect(audienceWhere("main", { roles: [] })).toEqual({
      audience: { in: [] },
    });
  });
});

describe("AUDIENCE_VALUES", () => {
  test("lists every audience in order", () => {
    expect(AUDIENCE_VALUES).toEqual(["PUBLIC", "NOLLNING", "BOARD", "DCHIP"]);
  });
});

describe("canUseAudience", () => {
  test("anyone can use the open audiences", () => {
    expect(canUseAudience(loggedOut, "PUBLIC")).toBe(true);
    expect(canUseAudience(member, "NOLLNING")).toBe(true);
  });

  test("restricted audiences need the role", () => {
    expect(canUseAudience(member, "BOARD")).toBe(false);
    expect(canUseAudience(member, "DCHIP")).toBe(false);
    expect(canUseAudience(board, "BOARD")).toBe(true);
    expect(canUseAudience(board, "DCHIP")).toBe(false);
    expect(canUseAudience(dchip, "DCHIP")).toBe(true);
  });

  test("keeping the current audience is always allowed", () => {
    expect(canUseAudience(member, "BOARD", "BOARD")).toBe(true);
  });

  test("the current audience does not unlock other ones", () => {
    expect(canUseAudience(member, "DCHIP", "BOARD")).toBe(false);
  });
});

describe("selectableAudiences", () => {
  test("offers what the user can read, in order", () => {
    expect(selectableAudiences(member)).toEqual(["PUBLIC", "NOLLNING"]);
    expect(selectableAudiences(both)).toEqual([
      "PUBLIC",
      "NOLLNING",
      "BOARD",
      "DCHIP",
    ]);
  });

  test("keeps the current audience in the list when editing", () => {
    expect(selectableAudiences(member, "BOARD")).toEqual([
      "PUBLIC",
      "NOLLNING",
      "BOARD",
    ]);
  });

  test("does not duplicate a current audience the user can read", () => {
    expect(selectableAudiences(board, "BOARD")).toEqual([
      "PUBLIC",
      "NOLLNING",
      "BOARD",
    ]);
  });
});
