import { NodeSDK } from "@opentelemetry/sdk-node";
import { getNodeAutoInstrumentations } from "@opentelemetry/auto-instrumentations-node";
import { OTLPTraceExporter } from "@opentelemetry/exporter-trace-otlp-http";
import { InstrumentationBase } from "@opentelemetry/instrumentation";
import { register } from "import-in-the-middle/register-hooks.mjs";

const instrumentations = getNodeAutoInstrumentations();

// Registers the ESM loader hook in-thread with `module.registerHooks()`.
// Only the modules the instrumentations patch are wrapped,
// leaving every other import untouched.
register({
  include: instrumentations.flatMap((instrumentation) =>
    instrumentation instanceof InstrumentationBase
      ? instrumentation
          .getModuleDefinitions()
          .map((moduleDefinition) => moduleDefinition.name)
      : [],
  ),
});

// This file runs before SvelteKit's `Server.init()`, which is what populates
// `$env/dynamic/*`, so those modules are still empty here.
const sdk = new NodeSDK({
  serviceName: process.env["PUBLIC_OTLP_SERVICE_NAME"],
  traceExporter: new OTLPTraceExporter({
    url: process.env["PUBLIC_OTLP_TRACE_EXPORT_URL"],
  }),
  instrumentations,
});

sdk.start();
