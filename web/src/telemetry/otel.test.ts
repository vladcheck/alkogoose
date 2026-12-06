import { describe, expect, it } from "vitest";
import { exporterUrl, parseTelemetryConfig, sentryIngestOrigin } from "@/telemetry/otel";

describe("parseTelemetryConfig", () => {
  it("accepts the /telemetry-config contract payload", () => {
    const config = parseTelemetryConfig({
      sentryDsn: "https://key@sentry.example/1",
      otlpEndpoint: "http://localhost:4318",
      sampleRate: 0.5,
    });
    expect(config).toEqual({
      sentryDsn: "https://key@sentry.example/1",
      otlpEndpoint: "http://localhost:4318",
      sampleRate: 0.5,
    });
  });

  it("tolerates an empty DSN and boundary sample rates", () => {
    expect(
      parseTelemetryConfig({ sentryDsn: "", otlpEndpoint: "http://x:1", sampleRate: 0 }),
    ).toEqual({ sentryDsn: "", otlpEndpoint: "http://x:1", sampleRate: 0 });
    expect(
      parseTelemetryConfig({ sentryDsn: "", otlpEndpoint: "http://x:1", sampleRate: 1 }),
    ).toEqual({ sentryDsn: "", otlpEndpoint: "http://x:1", sampleRate: 1 });
  });

  it("rejects non-object payloads", () => {
    expect(parseTelemetryConfig(null)).toBeNull();
    expect(parseTelemetryConfig("cfg")).toBeNull();
    expect(parseTelemetryConfig([1, 2])).toBeNull();
  });

  it("rejects wrong field types", () => {
    expect(parseTelemetryConfig({ sentryDsn: 5, otlpEndpoint: "u", sampleRate: 1 })).toBeNull();
    expect(parseTelemetryConfig({ sentryDsn: "", otlpEndpoint: null, sampleRate: 1 })).toBeNull();
    expect(parseTelemetryConfig({ sentryDsn: "", otlpEndpoint: "u", sampleRate: "1" })).toBeNull();
    expect(parseTelemetryConfig({ sentryDsn: "", otlpEndpoint: "u" })).toBeNull();
  });

  it("rejects out-of-range and non-finite sample rates", () => {
    expect(parseTelemetryConfig({ sentryDsn: "", otlpEndpoint: "u", sampleRate: -0.1 })).toBeNull();
    expect(parseTelemetryConfig({ sentryDsn: "", otlpEndpoint: "u", sampleRate: 1.5 })).toBeNull();
    expect(
      parseTelemetryConfig({ sentryDsn: "", otlpEndpoint: "u", sampleRate: Number.NaN }),
    ).toBeNull();
  });
});

describe("exporterUrl", () => {
  it("appends the traces path to a base endpoint", () => {
    expect(exporterUrl("http://localhost:4318")).toBe("http://localhost:4318/v1/traces");
    expect(exporterUrl("http://localhost:4318/")).toBe("http://localhost:4318/v1/traces");
  });

  it("keeps an endpoint that already targets the traces path", () => {
    expect(exporterUrl("http://collector.lan:4318/v1/traces")).toBe(
      "http://collector.lan:4318/v1/traces",
    );
  });
});

describe("sentryIngestOrigin", () => {
  it("derives the ingest origin from a well-formed DSN", () => {
    expect(sentryIngestOrigin("https://e2efake@o12345.ingest.invalid/1234")).toBe(
      "https://o12345.ingest.invalid",
    );
    expect(sentryIngestOrigin("http://localhost:9999/42")).toBe("http://localhost:9999");
  });

  it("rejects malformed or project-less DSNs", () => {
    expect(sentryIngestOrigin("")).toBeNull();
    expect(sentryIngestOrigin("not a dsn")).toBeNull();
    expect(sentryIngestOrigin("https://key@host.example")).toBeNull();
  });
});
