import { availableSearchIndexes, type SearchableIndex } from "./searchTypes";

/** Total number of results shown in the collapsed ⌘K result pool. */
export const SEARCH_POOL_SIZE = 12;

/** Display order in the ⌘K dialog. Also used to break allocation ties. */
export const commandSearchOrder = [
  "committees",
  "positions",
  "members",
  "events",
  "articles",
  "songs",
  "governingDocuments",
  "meetingDocuments",
] as const satisfies readonly SearchableIndex[];

const emptyAllocation = () =>
  Object.fromEntries(
    availableSearchIndexes.map((index) => [index, 0]),
  ) as Record<SearchableIndex, number>;

/**
 * Split `total` result slots between the categories that have results.
 *
 * Water-filling: every open category gets an equal share, but never more than
 * it has. Slots released by under-filled categories are redistributed among
 * the rest. Remainders go to the first categories in `order`.
 */
export const allocateSearchSlots = (
  counts: Partial<Record<SearchableIndex, number>>,
  {
    total = SEARCH_POOL_SIZE,
    order = commandSearchOrder,
  }: {
    total?: number;
    order?: readonly SearchableIndex[];
  } = {},
): Record<SearchableIndex, number> => {
  const allocation = emptyAllocation();
  const open = order.filter((index) => (counts[index] ?? 0) > 0);
  const available = open.reduce((sum, index) => sum + (counts[index] ?? 0), 0);
  let remaining = Math.min(total, available);

  while (remaining > 0 && open.length > 0) {
    const share = Math.floor(remaining / open.length);

    if (share === 0) {
      for (let i = 0; i < remaining && i < open.length; i++) {
        allocation[open[i]!] += 1;
      }
      break;
    }

    let assigned = 0;
    for (const index of open) {
      const take = Math.min((counts[index] ?? 0) - allocation[index], share);
      allocation[index] += take;
      remaining -= take;
      assigned += take;
    }
    if (assigned === 0) break;

    for (let i = open.length - 1; i >= 0; i--) {
      if (allocation[open[i]!] >= (counts[open[i]!] ?? 0)) open.splice(i, 1);
    }
  }

  return allocation;
};
