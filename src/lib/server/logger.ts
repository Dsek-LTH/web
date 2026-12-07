import { env } from "$env/dynamic/private";
import { formatWithOptions } from "node:util";
import pino, { type Level, type LoggerOptions } from "pino";

// Logs one JSON object per line in deployments, which Loki can parse with `| json`,
// and readable text during development.
// In production, OpenTelemetry's pino instrumentation (src/instrumentation.server.ts)
// adds trace_id and span_id to lines logged while handling a request.
// Log with fields, like logger.info({ albumId: id }, "album created"),
// not with values formatted into the message.

const logLevel = (() => {
  const level = env.LOG_LEVEL?.toLowerCase();

  return level in pino.levels.values ? (level as Level) : "info";
})();

const isJson =
  env.LOG_FORMAT?.toLowerCase() === "json" ||
  process.env["NODE_ENV"] === "production";

const options: LoggerOptions = {
  level: logLevel,
  // Leaves out pid and hostname, as the log collector adds the pod.
  base: undefined,
  timestamp: pino.stdTimeFunctions.isoTime,
  errorKey: "error",
  messageKey: "message",
};

// pino-pretty is a dev dependency, so it's only loaded when it's used.
export const logger = isJson
  ? pino({
      ...options,
      // "info" instead of pino's numbers, which Grafana recognizes as a log level.
      formatters: { level: (label) => ({ level: label }) },
    })
  : pino(options, (await import("pino-pretty")).default({ colorize: true }));

// Formats arguments the way console does,
// with an infinite breakLength to keep objects on one line.
function formatConsoleArguments(consoleArguments: unknown[]): string {
  return formatWithOptions({ breakLength: Infinity }, ...consoleArguments);
}

// Logs one console call through the logger.
// The first error among the arguments goes in the error field,
// so its type, message and stack can be filtered on in Loki.
// pino has room for only one error, so any others are formatted into the message,
// stack included, like console would print them.
function logConsoleCall(level: Level, consoleArguments: unknown[]) {
  const errorIndex = consoleArguments.findIndex(
    (argument) => argument instanceof Error,
  );
  if (errorIndex === -1) {
    logger[level](formatConsoleArguments(consoleArguments));
    return;
  }

  const error = consoleArguments[errorIndex] as Error;
  const message = formatConsoleArguments(
    consoleArguments.filter((_argument, index) => index !== errorIndex),
  );
  logger[level]({ error }, message || error.message);
}

// Libraries and older code log with console.
// In JSON mode that goes through the logger too,
// as plain text lines would have no level and a stack would be split over many lines in Loki.
// In development console is left alone, since Vite logs with it as well.
if (isJson) {
  console.debug = (...consoleArguments) =>
    logConsoleCall("debug", consoleArguments);
  console.info = (...consoleArguments) =>
    logConsoleCall("info", consoleArguments);
  console.log = (...consoleArguments) =>
    logConsoleCall("info", consoleArguments);
  console.warn = (...consoleArguments) =>
    logConsoleCall("warn", consoleArguments);
  console.error = (...consoleArguments) =>
    logConsoleCall("error", consoleArguments);

  // Node would print these to stderr itself, as plain text over many lines,
  // and then exit.
  // This logs them as one line instead, and still exits,
  // since the process can be in a broken state.
  // pino writes the line out on exit, before the process ends.
  process.on("uncaughtException", (error) => {
    logger.fatal({ error }, "uncaught exception");
    process.exit(1);
  });
  process.on("unhandledRejection", (reason) => {
    logger.fatal({ error: reason }, "unhandled promise rejection");
    process.exit(1);
  });
}
