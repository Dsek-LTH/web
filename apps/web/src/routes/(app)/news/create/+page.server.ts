import { createArticle } from "$lib/news/server/actions";
import type { Actions } from "./$types";

// Go decides who may create an article.
export const actions: Actions = {
  default: createArticle,
};
