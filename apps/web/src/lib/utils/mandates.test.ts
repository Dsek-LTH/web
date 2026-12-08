import { expect, test } from "vitest";
import { isElectus } from "./mandates";

test("future mandate is electus", () => {
  const now = new Date(2026, 0, 15, 12);
  expect(isElectus(new Date(2026, 0, 16), now)).toBe(true);
  expect(isElectus("2028-01-01", now)).toBe(true);
});

test("started mandate is not electus", () => {
  const now = new Date(2026, 0, 15, 12);
  expect(isElectus(new Date(2026, 0, 15), now)).toBe(false);
  expect(isElectus("2026-01-01", now)).toBe(false);
  expect(isElectus(undefined, now)).toBe(false);
});
