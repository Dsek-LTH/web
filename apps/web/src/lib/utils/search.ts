import type {
  SearchDataWithType,
  SearchResultsPage,
} from "$lib/search/searchTypes";

export function isSearchResultData(data: unknown): data is {
  results: SearchDataWithType[];
} {
  return (
    typeof data === "object" &&
    data !== null &&
    "results" in data &&
    Array.isArray(data["results"])
  );
}

export function isSearchPageData(data: unknown): data is SearchResultsPage {
  if (!isSearchResultData(data)) return false;
  const totals = (data as { totals?: unknown }).totals;
  return (
    typeof totals === "object" &&
    totals !== null &&
    !Array.isArray(totals) &&
    Object.values(totals).every(
      (value) => typeof value === "number" && Number.isFinite(value),
    )
  );
}
