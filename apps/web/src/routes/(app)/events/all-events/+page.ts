import eventPageLoad from "../EventPageLoad";
import type { PageLoad } from "./$types";

// Lists removed events too, which Go only allows with event:update.
export const load: PageLoad = eventPageLoad(true);
