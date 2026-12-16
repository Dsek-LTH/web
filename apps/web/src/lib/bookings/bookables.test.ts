import { describe, expect, test } from "vitest";
import type { components } from "$lib/api/schema";
import {
  bookablesPerCategory,
  groupByCategory,
  optionalText,
  selectableBookables,
  toBookableInput,
} from "./bookables";

type Bookable = components["schemas"]["Bookable"];

const category = (id: string, name: string) => ({ id, name, nameSv: name });

const bookable = (id: string, overrides: Partial<Bookable> = {}): Bookable => ({
  id,
  name: id,
  nameSv: id,
  isDisabled: false,
  ...overrides,
});

describe("selectableBookables", () => {
  const enabled = bookable("enabled");
  const disabled = bookable("disabled", { isDisabled: true });

  test("hides disabled bookables from a new booking", () => {
    expect(selectableBookables([enabled, disabled], [])).toEqual([enabled]);
  });

  test("keeps a disabled bookable the booking already has", () => {
    expect(selectableBookables([enabled, disabled], ["disabled"])).toEqual([
      enabled,
      disabled,
    ]);
  });
});

describe("groupByCategory", () => {
  test("groups in first-seen order, uncategorized under the label", () => {
    const rooms = category("rooms", "Rooms");
    const things = category("things", "Things");
    const groups = groupByCategory(
      [
        bookable("a", { category: rooms }),
        bookable("b"),
        bookable("c", { category: things }),
        bookable("d", { category: rooms }),
      ],
      "Other",
    );
    expect(
      groups.map(({ id, name, items }) => [id, name, items.map((b) => b.id)]),
    ).toEqual([
      ["rooms", "Rooms", ["a", "d"]],
      ["", "Other", ["b"]],
      ["things", "Things", ["c"]],
    ]);
  });
});

describe("toBookableInput", () => {
  test("keeps every field and applies changes", () => {
    const input = toBookableInput(
      bookable("a", {
        nameEn: "A",
        door: "idet",
        categoryId: "rooms",
        category: category("rooms", "Rooms"),
      }),
      { isDisabled: true },
    );
    expect(input).toEqual({
      nameSv: "a",
      nameEn: "A",
      isDisabled: true,
      door: "idet",
      categoryId: "rooms",
    });
  });
});

describe("optionalText", () => {
  test.each([
    ["", undefined],
    ["   ", undefined],
    [" Room ", "Room"],
  ])("%j becomes %j", (value, expected) => {
    expect(optionalText(value)).toBe(expected);
  });
});

describe("bookablesPerCategory", () => {
  test("lists every category, then uncategorized bookables", () => {
    const groups = bookablesPerCategory(
      [category("rooms", "Rooms"), category("empty", "Empty")],
      [
        bookable("a", { categoryId: "rooms" }),
        bookable("b"),
        bookable("c", { categoryId: "deleted" }),
      ],
    );
    expect(
      groups.map(({ category, items }) => [
        category?.id,
        items.map((b) => b.id),
      ]),
    ).toEqual([
      ["rooms", ["a"]],
      ["empty", []],
      [undefined, ["b", "c"]],
    ]);
  });

  test("leaves out the uncategorized group when it would be empty", () => {
    expect(bookablesPerCategory([], [])).toEqual([]);
  });
});
