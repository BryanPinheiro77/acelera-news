import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";

export function loopbackOrigin(value) {
  const origin = new URL(value);
  assert.ok(origin.protocol === "http:" && ["127.0.0.1", "localhost"].includes(origin.hostname) && origin.pathname === "/" && !origin.username && !origin.password && !origin.search && !origin.hash, "Use a loopback development origin");
  return origin;
}

// Shared by the two opt-in Orca suites; no browser dependency or CI activation.
export function browserSession(origin, path) {
  const cli = process.env.ACELERA_ORCA_CLI ?? process.env.ORCA_CLI_COMMAND ?? (process.platform === "linux" ? "orca-ide" : "orca");
  function command(...args) {
    const response = JSON.parse(execFileSync(cli, [...args, "--json"], { encoding: "utf8" }));
    assert.equal(response.ok, true, JSON.stringify(response.error));
    return response.result;
  }
  const url = new URL(path,origin).href;
  const page = command("tab", "create", "--url", url).browserPageId;
  const browser = (...args) => command(...args,"--page",page);
  // Orca returns string values verbatim; serialize in-page to preserve their type.
  const evaluate = (expression) => JSON.parse(browser("eval","--expression",`JSON.stringify(${expression})`).result);
  const close = () => command("tab","close","--page",page);
  return { url,browser,evaluate,close };
}
