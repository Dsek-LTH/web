import {
  CLIENT_ERROR_REPORT_URL,
  MAX_FIELD_LENGTHS,
  type ClientErrorReport,
  type ClientErrorSource,
  type TruncatableField,
} from "$lib/utils/clientErrorReport";

// We cap it to not overload Loki.
const MAX_REPORTS_PER_PAGE_LOAD = 10;

let reportCount = 0;

function describeError(
  error: unknown,
): Pick<ClientErrorReport, "message" | "stack"> {
  let message, stack;

  if (error instanceof Error) {
    message = error.message;
    stack = error.stack;
  } else {
    message = String(error);
  }

  return { message, stack };
}

// Cuts fields that are too long, and lists them so the log line says it's incomplete.
function truncateReport(report: ClientErrorReport): ClientErrorReport {
  const truncatedFields: TruncatableField[] = [];

  function truncate(field: TruncatableField, value: string): string {
    const maxLength = MAX_FIELD_LENGTHS[field];

    if (value.length > maxLength) {
      truncatedFields.push(field);

      return value.slice(0, maxLength);
    }

    return value;
  }

  const truncatedReport: ClientErrorReport = {
    ...report,

    path: truncate("path", report.path),
    message: truncate("message", report.message),
    stack:
      report.stack === undefined ? undefined : truncate("stack", report.stack),

    truncatedFields: truncatedFields.length > 0 ? truncatedFields : undefined,
  };

  return truncatedReport;
}

// Sends an error to the server so it ends up in the logs.
// This runs inside error handlers, so it must never throw.
export function reportClientError(source: ClientErrorSource, error: unknown) {
  // One report past the limit is sent, to say that errors are being left out from here on.
  if (reportCount > MAX_REPORTS_PER_PAGE_LOAD) {
    return;
  }
  reportCount++;
  const isOverLimit = reportCount > MAX_REPORTS_PER_PAGE_LOAD;

  try {
    let fullReport;

    if (isOverLimit) {
      fullReport = {
        message: `Reached the limit of ${MAX_REPORTS_PER_PAGE_LOAD} error reports for this page load, so later errors aren't reported`,
      };
    } else {
      fullReport = describeError(error);
    }

    const truncatedReport = truncateReport({
      source,
      // Only the path is sent, since the query string can hold tokens or personal data.
      path: window.location.pathname,
      ...fullReport,
    });

    fetch(CLIENT_ERROR_REPORT_URL, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify(truncatedReport),
      // Lets the report finish even if the user navigates away.
      keepalive: true,
    }).catch(() => {
      // Failed to log; nothing to do.
    });
  } catch {
    // Failed to log; nothing to do.
  }
}
