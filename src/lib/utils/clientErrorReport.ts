import { z } from "zod";

// Shared by the browser, which sends error reports, and the endpoint that logs them.

export const CLIENT_ERROR_REPORT_URL = "/api/client-errors";

// Each report becomes one log line, and Loki has a maximum line size.
// The browser cuts longer fields to these lengths and lists them in truncatedFields.
export const MAX_FIELD_LENGTHS = {
  path: 500,
  message: 1000,
  stack: 4000,
} as const;

export type TruncatableField = keyof typeof MAX_FIELD_LENGTHS;

export const clientErrorReportSchema = z.object({
  // "load" is an error SvelteKit caught while loading or rendering a page.
  // "error" and "unhandledrejection" are the window events of the same names.
  source: z.enum(["load", "error", "unhandledrejection"]),
  path: z.string().startsWith("/").max(MAX_FIELD_LENGTHS.path),
  message: z.string().max(MAX_FIELD_LENGTHS.message),
  stack: z.string().max(MAX_FIELD_LENGTHS.stack).optional(),
  truncatedFields: z.array(z.enum(["path", "message", "stack"])).optional(),
});

export type ClientErrorReport = z.infer<typeof clientErrorReportSchema>;
export type ClientErrorSource = ClientErrorReport["source"];
