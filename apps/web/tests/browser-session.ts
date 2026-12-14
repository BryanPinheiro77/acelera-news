import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";

export function loopbackOrigin(value: string) {
  const origin = new URL(value);
  assert.ok(origin.protocol === "http:" && ["127.0.0.1", "localhost"].includes(origin.hostname) && origin.pathname === "/" && !origin.username && !origin.password && !origin.search && !origin.hash, "Use a loopback development origin");
  return origin;
}

// Shared by the opt-in Orca suites; no browser dependency or CI activation.
export function browserSession(origin: URL, path: string) {
  const cli = process.env.ACELERA_ORCA_CLI ?? process.env.ORCA_CLI_COMMAND ?? (process.platform === "linux" ? "orca-ide" : "orca");
  function command(...args: string[]): Record<string, unknown> {
    const response: unknown = JSON.parse(execFileSync(cli, [...args, "--json"], { encoding: "utf8" }));
    assert.ok(response && typeof response === "object" && "ok" in response && response.ok === true, "Orca command failed");
    assert.ok("result" in response && response.result && typeof response.result === "object");
    return Object.fromEntries(Object.entries(response.result));
  }
  const url = new URL(path,origin).href;
  const page = command("tab", "create", "--url", url).browserPageId;
  assert.ok(typeof page === "string");
  const browser = (...args: string[]) => command(...args,"--page",page);
  // Orca returns string values verbatim; serialize in-page to preserve their type.
  const evaluate = (expression: string): unknown => {
    const result = browser("eval","--expression",`JSON.stringify(${expression})`).result;
    assert.ok(typeof result === "string");
    return JSON.parse(result);
  };
  const close = () => command("tab","close","--page",page);
  return { url,browser,evaluate,close };
}
