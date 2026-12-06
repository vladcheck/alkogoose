// Sentry errors-only bootstrap (ticket #72, ADR-0004): the browser SDK
// reports frontend errors to Sentry SaaS while tracing stays owned by the
// OTel JS provider (otel.ts) — error events flow to SaaS, spans to the
// self-hosted collector; the two channels never mix.
//
// Contract: initSentry consumes the SAME parsed /telemetry-config result as
// initBrowserTracing (both called from initFromConfig) — no separate fetch,
// no baked DSN, one config round-trip before first render. A DSN that is
// missing, empty, or not https:// means "no Sentry": init is skipped
// entirely and silently (per docs an unset DSN already makes the SDK send
// nothing; the guard also keeps malformed values from producing SDK
// warnings, so the console stays clean either way).
//
// Deliberately not configured: session replay stays off (ADR-0004), and no
// browserTracingIntegration is installed — with tracing zeroed below, that
// integration would add fetch/XHR instrumentation overhead without
// producing a single Sentry span.
import * as Sentry from "@sentry/react";
import type { TelemetryConfig } from "@/telemetry/otel";

/** InitSentry wires the error-only SDK; silent no-op without a https DSN. */
export function initSentry(config: TelemetryConfig): void {
  if (!config.sentryDsn.startsWith("https://")) return;
  Sentry.init({
    dsn: config.sentryDsn,
    // Tracing belongs to OTel (ADR-0004), so Sentry's trace sampling is
    // hard-zeroed instead of derived from config.sampleRate — that value
    // feeds the OTel trace-id sampler in otel.ts. Error capture keeps the
    // SDK default sample rate of 1.0 (ADR: dev default 100%).
    tracesSampleRate: 0,
    // Vite's build mode: development in dev, production in the embedded
    // image build. The config route carries no environment field, and no
    // release is set — the SPA has no cheap runtime notion of the gateway
    // image version it was embedded into.
    environment: import.meta.env.MODE || "development",
  });
}
