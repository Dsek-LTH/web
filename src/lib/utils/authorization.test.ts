import { expect, test } from "vitest";
import { getDerivedRoles, isElectus } from "./authorization";

test("signed out user", () => {
  expect(getDerivedRoles()).toEqual(["*"]);
});

test("signed in user with no groups", () => {
  expect(getDerivedRoles([], true)).toEqual(["*", "_"]);
});

test("signed in user with one simple group", () => {
  expect(getDerivedRoles(["group"])).toEqual(["group", "*", "_"]);
});

test("signed in user with complex groups", () => {
  expect(getDerivedRoles(["dsek.infu.mdlm", "dsek.ordf"])).toEqual([
    "dsek",
    "dsek.infu",
    "dsek.infu.mdlm",
    "dsek.ordf",
    "*",
    "_",
  ]);
});

test("future mandate is electus", () => {
  const now = new Date(2026, 0, 15, 12);
  expect(isElectus({ startDate: new Date(2026, 0, 16) }, now)).toBe(true);
  expect(isElectus({ startDate: new Date(2028, 0, 1) }, now)).toBe(true);
});

test("started mandate is not electus", () => {
  const now = new Date(2026, 0, 15, 12);
  expect(isElectus({ startDate: new Date(2026, 0, 15) }, now)).toBe(false);
  expect(isElectus({ startDate: new Date(2026, 0, 1) }, now)).toBe(false);
});
