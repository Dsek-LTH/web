import type { components } from "$lib/api/schema";

type Bookable = components["schemas"]["Bookable"];
type BookableInput = components["schemas"]["BookableInput"];

/**
 * The bookables a booking form offers: every enabled one, plus disabled
 * ones the request already has. Go lets a request keep a bookable that was
 * disabled after it was made, but never add one.
 */
export function selectableBookables<
  T extends Pick<Bookable, "id" | "isDisabled">,
>(bookables: T[], alreadyBooked: readonly string[]): T[] {
  return bookables.filter(
    (bookable) => !bookable.isDisabled || alreadyBooked.includes(bookable.id),
  );
}

export type BookableGroup<T> = {
  id: string;
  name: string;
  items: T[];
};

/**
 * Groups bookables by category, in the order the categories first appear;
 * bookables without one go under `otherLabel`.
 */
export function groupByCategory<T extends Pick<Bookable, "category">>(
  bookables: T[],
  otherLabel: string,
): Array<BookableGroup<T>> {
  const groups = new Map<string, BookableGroup<T>>();
  for (const bookable of bookables) {
    const id = bookable.category?.id ?? "";
    let group = groups.get(id);
    if (!group) {
      group = { id, name: bookable.category?.name ?? otherLabel, items: [] };
      groups.set(id, group);
    }
    group.items.push(bookable);
  }
  return [...groups.values()];
}

/** The PUT body that saves `bookable` as it is, with `changes` applied. */
export function toBookableInput(
  bookable: Bookable,
  changes: Partial<BookableInput> = {},
): BookableInput {
  return {
    nameSv: bookable.nameSv,
    nameEn: bookable.nameEn,
    isDisabled: bookable.isDisabled,
    door: bookable.door,
    categoryId: bookable.categoryId,
    ...changes,
  };
}

/** A trimmed optional text field: blank means unset. */
export function optionalText(value: string): string | undefined {
  const trimmed = value.trim();
  return trimmed === "" ? undefined : trimmed;
}

/**
 * Every category with its bookables, empty ones included, then the
 * bookables without a (known) category under `category: undefined` if
 * there are any.
 */
export function bookablesPerCategory<
  C extends { id: string },
  T extends Pick<Bookable, "categoryId">,
>(
  categories: C[],
  bookables: T[],
): Array<{ category: C | undefined; items: T[] }> {
  const groups: Array<{ category: C | undefined; items: T[] }> = categories.map(
    (category) => ({
      category,
      items: bookables.filter(({ categoryId }) => categoryId === category.id),
    }),
  );
  const known = new Set(categories.map(({ id }) => id));
  const rest = bookables.filter(
    ({ categoryId }) => !categoryId || !known.has(categoryId),
  );
  if (rest.length > 0) groups.push({ category: undefined, items: rest });
  return groups;
}
