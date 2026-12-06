import * as Sentry from "@sentry/react";
import type { BrowserOptions, Event } from "@sentry/react";
import { act, cleanup, waitFor } from "@testing-library/react";
import type { Root, RootOptions } from "react-dom/client";
import { createRoot } from "react-dom/client";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AppErrorBoundary } from "@/telemetry/errorBoundary";
import { initSentry } from "@/telemetry/sentry";

// init is routed through a per-test impl so the gating tests observe it
// without booting a real client, while the boundary tests pass through to
// the real SDK (impl null) and assert against its actual capture pipeline.
const initControl = vi.hoisted(() => ({
  impl: null as null | ((options: BrowserOptions) => void),
}));
vi.mock("@sentry/react", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@sentry/react")>();
  return {
    ...actual,
    init: (options: Parameters<typeof actual.init>[0]) =>
      initControl.impl ? initControl.impl(options) : actual.init(options),
  };
});

const CONFIG = { sentryDsn: "https://key@sentry.example/1", otlpEndpoint: "", sampleRate: 1 };

/** Bomb throws a render-phase error, like any app component crash. */
function Bomb(): ReactNode {
  throw new Error("boundary-smoke");
}

interface Capture {
  container: HTMLElement;
  events: Event[];
}

// renderCapturing mounts into its own container via raw createRoot, so
// afterEach must unmount it and remove the node itself: RTL's cleanup()
// only removes RTL-rendered containers, and the suite runs with
// isolate: false — leaked banner-error nodes would collide with later
// files' role="alert" queries (this bit TextInput.test.tsx in CI).
let liveRoot: Root | null = null;
let liveContainer: HTMLElement | null = null;

/** Renders the boundary around a crashing child against the real SDK. */
async function renderCapturing(rootOptions?: RootOptions): Promise<Capture> {
  const events: Event[] = [];
  Sentry.init({
    dsn: CONFIG.sentryDsn,
    tracesSampleRate: 0,
    beforeSend: (event) => {
      events.push(event);
      return event;
    },
    // Swallow envelopes: assertions read beforeSend events, nothing ships.
    transport: () => ({
      send: () => Promise.resolve({}),
      flush: async () => true,
    }),
  });
  const container = document.createElement("div");
  document.body.append(container);
  const root = createRoot(container, rootOptions);
  liveRoot = root;
  liveContainer = container;
  await act(async () => {
    root.render(
      <AppErrorBoundary>
        <Bomb />
      </AppErrorBoundary>,
    );
  });
  await waitFor(() => expect(events).toHaveLength(1));
  expect(events[0]?.exception?.values?.[0]?.value).toBe("boundary-smoke");
  return { container, events };
}

afterEach(() => {
  const root = liveRoot;
  const container = liveContainer;
  liveRoot = null;
  liveContainer = null;
  if (root && container) {
    act(() => {
      root.unmount();
    });
    container.remove();
  }
  cleanup();
  initControl.impl = null;
  Sentry.getClient()?.close();
});

describe("initSentry", () => {
  it("skips init entirely on an empty DSN", () => {
    const init = vi.fn<(options: BrowserOptions) => void>();
    initControl.impl = init;
    initSentry({ ...CONFIG, sentryDsn: "" });
    expect(init).not.toHaveBeenCalled();
    expect(Sentry.getClient()).toBeUndefined();
  });

  it("skips init on a non-https DSN", () => {
    const init = vi.fn<(options: BrowserOptions) => void>();
    initControl.impl = init;
    initSentry({ ...CONFIG, sentryDsn: "http://key@sentry.example/1" });
    expect(init).not.toHaveBeenCalled();
  });

  it("inits once with errors-only derived options on a valid DSN", () => {
    const init = vi.fn<(options: BrowserOptions) => void>();
    initControl.impl = init;
    initSentry(CONFIG);
    expect(init).toHaveBeenCalledTimes(1);
    const options = init.mock.calls[0]?.[0];
    expect(options?.dsn).toBe(CONFIG.sentryDsn);
    // OTel owns tracing (ADR-0004): Sentry must never sample traces, and
    // error capture stays at the SDK default of 1.0. Replay stays off.
    expect(options?.tracesSampleRate).toBe(0);
    expect(options?.sampleRate).toBeUndefined();
    expect(options?.replaysSessionSampleRate).toBeUndefined();
  });
});

describe("AppErrorBoundary", () => {
  it("renders the banner fallback and reports the error once", async () => {
    const { container } = await renderCapturing();
    expect(container.querySelector('[data-testid="banner-error"]')).not.toBeNull();
    expect(container.textContent).toContain("Что-то пошло не так");
  });

  it("does not double-report when React 19 root hooks are wired", async () => {
    // main.tsx wires onCaughtError: Sentry.reactErrorHandler() at the root;
    // for a boundary-caught error that handler fires in addition to the
    // boundary's own capture, and the SDK's default Dedupe integration must
    // drop the duplicate.
    const { container, events } = await renderCapturing({
      onCaughtError: Sentry.reactErrorHandler(),
      onUncaughtError: Sentry.reactErrorHandler(),
      onRecoverableError: Sentry.reactErrorHandler(),
    });
    // Drain the commit's pending microtasks: both captures are synchronous
    // in the same commit, so a duplicate would already be recorded here.
    await act(async () => {
      await Sentry.flush();
    });
    expect(events).toHaveLength(1);
    expect(container.querySelector('[data-testid="banner-error"]')).not.toBeNull();
  });
});
