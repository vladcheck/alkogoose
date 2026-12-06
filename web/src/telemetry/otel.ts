// Browser tracing bootstrap (ticket #71, ADR-0004): fetch the gateway's
// runtime telemetry config, then register an OTel JS tracer provider
// whose spans reach the collector over OTLP/HTTP with W3C traceparent on
// same-origin API calls — letting gateway spans join one Tempo waterfall.
//
// Contract: main.tsx awaits initFromConfig() BEFORE createRoot, so the
// first /v1 fetches (catalog, shops fire in effects right after the first
// render) are already instrumented — a fire-and-forget init races them and
// drops traceparent on the page-load waterfall, which is exactly the span
// set #71 must trace. The same fetched config also boots the errors-only
// Sentry SDK (#72, sentry.ts): the two telemetry channels are independent,
// either may be on while the other is off. It degrades silently (config
// fetch failure or an empty endpoint means telemetry stays off; no console
// output — the one same-origin round-trip before first render is the cost),
// and keeps the bundle lean (individual fetch instrumentation — no
// auto-instrumentations-web / zone.js).
import { context, propagation, trace } from "@opentelemetry/api";
import { W3CTraceContextPropagator } from "@opentelemetry/core";
import { OTLPTraceExporter } from "@opentelemetry/exporter-trace-otlp-http";
import { registerInstrumentations } from "@opentelemetry/instrumentation";
import { FetchInstrumentation } from "@opentelemetry/instrumentation-fetch";
import { resourceFromAttributes } from "@opentelemetry/resources";
import {
  BatchSpanProcessor,
  ParentBasedSampler,
  StackContextManager,
  TraceIdRatioBasedSampler,
  TracerProvider,
} from "@opentelemetry/sdk-trace";
import { isRecord } from "@/api/guards";
import { initSentry } from "@/telemetry/sentry";

/** JSON contract of GET /telemetry-config (see #71/#72). */
export interface TelemetryConfig {
  sentryDsn: string;
  otlpEndpoint: string;
  sampleRate: number;
}

const OTLP_TRACES_PATH = "/v1/traces";

/** ParseTelemetryConfig validates the config payload; null = unusable. */
export function parseTelemetryConfig(data: unknown): TelemetryConfig | null {
  if (!isRecord(data)) return null;
  const { sentryDsn, otlpEndpoint, sampleRate } = data;
  if (typeof sentryDsn !== "string" || typeof otlpEndpoint !== "string") return null;
  if (typeof sampleRate !== "number" || !Number.isFinite(sampleRate)) return null;
  if (sampleRate < 0 || sampleRate > 1) return null;

  return { sentryDsn, otlpEndpoint, sampleRate };
}

/** ExporterUrl turns the served base endpoint into the traces ingest URL. */
export function exporterUrl(otlpEndpoint: string): string {
  const base = otlpEndpoint.endsWith("/") ? otlpEndpoint.slice(0, -1) : otlpEndpoint;
  return base.endsWith(OTLP_TRACES_PATH) ? base : `${base}${OTLP_TRACES_PATH}`;
}

/** SentryIngestOrigin derives the DSN's ingest origin; null when unusable. */
export function sentryIngestOrigin(dsn: string): string | null {
  try {
    const url = new URL(dsn);
    if (url.protocol !== "https:" && url.protocol !== "http:") return null;
    if (!url.hostname || !url.pathname.split("/").filter(Boolean).length) return null;
    return url.origin;
  } catch {
    return null;
  }
}

/**
 * FlushOnHide drains the span queue when the page is being hidden or unloaded: BatchSpanProcessor's
 * 5s cadence means the last spans of a short-lived tab session would otherwise never reach the
 * collector.
 */
function flushOnHide(provider: TracerProvider): void {
  const flush = (): void => {
    void provider.forceFlush().catch(() => {
      // A dead collector must not turn page unload into unhandled rejections.
    });
  };
  document.addEventListener("pagehide", flush);
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "hidden") flush();
  });
}

/** InitBrowserTracing registers provider + propagator + fetch hooks. */
export function initBrowserTracing(config: TelemetryConfig): void {
  const provider = new TracerProvider({
    resource: resourceFromAttributes({ "service.name": "spo-alkogoose-web" }),
    sampler: new ParentBasedSampler({
      root: new TraceIdRatioBasedSampler(config.sampleRate),
    }),
    spanProcessors: [
      new BatchSpanProcessor({
        // Silently dropped batches on a dead collector: OTel diag stays
        // unset (noop logger), export failures never reach the console.
        exporter: new OTLPTraceExporter({ url: exporterUrl(config.otlpEndpoint) }),
      }),
    ],
  });
  trace.setGlobalTracerProvider(provider);
  flushOnHide(provider);
  propagation.setGlobalPropagator(new W3CTraceContextPropagator());
  // Without a context manager context.active() stays ROOT and the fetch
  // instrumentation's context.with(...) is a pass-through: no span ever
  // reaches propagation.inject, so no traceparent goes out. The SDK's
  // stack manager covers the synchronous request path; async context
  // tracking would need zone.js, deliberately skipped for bundle size.
  context.setGlobalContextManager(new StackContextManager().enable());
  // Never trace our own uploads: the exporter's spans would create spans,
  // and Sentry envelope uploads are errors-only pipeline noise (both may
  // be active at once — #72).
  const ignoreUrls = [exporterUrl(config.otlpEndpoint)];
  const sentryOrigin = sentryIngestOrigin(config.sentryDsn);
  if (sentryOrigin) ignoreUrls.push(sentryOrigin);
  registerInstrumentations({
    instrumentations: [
      new FetchInstrumentation({
        ignoreUrls,
      }),
    ],
  });
}

/** InitFromConfig fetches the runtime config; every failure = telemetry off. */
export async function initFromConfig(): Promise<void> {
  try {
    const response = await fetch("/telemetry-config", { cache: "no-store" });
    if (!response.ok) return;
    const config = parseTelemetryConfig(await response.json());
    if (!config) return;
    initSentry(config);
    // Empty otlpEndpoint is a deliberate "no browser tracing" signal.
    if (config.otlpEndpoint === "") return;
    initBrowserTracing(config);
  } catch {
    // Config unreachable or malformed: the app runs unaffected (ADR-0004).
  }
}
