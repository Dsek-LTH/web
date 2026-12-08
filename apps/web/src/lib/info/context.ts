import { getContext, setContext } from "svelte";

const KEY = Symbol("info-page-slug");

/** Lets nested editor components know which page they belong to. */
export const setInfoPageSlug = (getSlug: () => string) =>
  setContext(KEY, getSlug);

export const getInfoPageSlug = () => getContext<() => string>(KEY);
