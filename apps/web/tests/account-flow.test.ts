import assert from "node:assert/strict";
import { test } from "node:test";
import { type AccountRequest, type CookieJar, changePassword, deleteAccount, login, logout, refresh, register, requestReset, reset, verify } from "../src/lib/account-flow.ts";
import { languageCookie } from "../src/lib/i18n/locales.ts";
import { sessionCookie, type AccountCall } from "../src/lib/account-api.ts";

// PR Reviewer (#69): the Server Action logic, with real headers and cookie
// options, against a fake Go API that records every call.
const origin = "https://news.example.test";
const token = "A".repeat(43);
const rotated = "B".repeat(43);

type Call = { operation: string; method: string; data?: Record<string, string | boolean>; token?: string };

function harness(headers: Record<string, string>, responses: Record<string, Response>, session?: string, extra: Record<string, string> = {}) {
  const calls: Call[] = [];
  const store = new Map<string, string>([...(session ? [[sessionCookie, session] as [string, string]] : []), ...Object.entries(extra)]);
  const sets: { value: string; maxAge: number; httpOnly: boolean; sameSite: string; path: string }[] = [];
  const cookies: CookieJar = {
    get: (name) => store.has(name) ? { value: store.get(name)! } : undefined,
    set: (name, value, options) => {
      assert.equal(name, sessionCookie);
      sets.push({ value, maxAge: options.maxAge, httpOnly: options.httpOnly, sameSite: options.sameSite, path: options.path });
      if (options.maxAge === 0) store.delete(name); else store.set(name, value);
    },
  };
  const api: AccountCall = async (operation, method, data, bearer) => {
    calls.push({ operation, method, data, token: bearer });
    return responses[operation]?.clone() ?? new Response(null, { status: 503 });
  };
  const request: AccountRequest = { headers: new Headers(headers), origin, cookies, api };
  return { request, calls, sets, store };
}

const form = (values: Record<string, string>) => {
  const data = new FormData();
  for (const [key, value] of Object.entries(values)) data.set(key, value);
  return data;
};
const tokenResponse = (value: string) => Response.json({ token: value });

const foreign: Record<string, string>[] = [
  { origin: "https://evil.example" },
  { origin: "null" },
  {},
  { "sec-fetch-site": "cross-site" },
  // A forwarded host that matches the foreign origin does not make it trusted.
  { origin: "https://evil.example", host: "evil.example", "x-forwarded-host": "evil.example" },
];

test("rejected origins never reach Go or touch the cookie", async () => {
  for (const headers of foreign) {
    const actions = [
      (r: AccountRequest) => login(r, form({ email: "reader@example.test", password: "synthetic-password" })),
      (r: AccountRequest) => logout(r),
      (r: AccountRequest) => changePassword(r, form({ currentPassword: "old-password-1", password: "new-password-12" })),
      (r: AccountRequest) => deleteAccount(r, form({ currentPassword: "old-password-1", confirm: "yes" })),
    ];
    for (const action of actions) {
      const { request, calls, sets, store } = harness(headers, { login: tokenResponse(token), logout: new Response(null, { status: 204 }) }, token);
      assert.equal(await action(request), "unavailable", JSON.stringify(headers));
      assert.equal(calls.length, 0);
      assert.equal(sets.length, 0);
      assert.equal(store.get(sessionCookie), token);
    }
  }
});

test("login stores the Go token as an HttpOnly Lax cookie; failures store nothing", async () => {
  const signedIn = harness({ origin }, { login: tokenResponse(token) });
  assert.equal(await login(signedIn.request, form({ email: "reader@example.test", password: "synthetic-password" })), null);
  assert.deepEqual(signedIn.sets, [{ value: token, maxAge: 7 * 24 * 60 * 60, httpOnly: true, sameSite: "lax", path: "/" }]);

  for (const [response, result] of [
    [new Response(null, { status: 401 }), "invalid"],
    [new Response(null, { status: 429 }), "limited"],
    [Response.json({ token: "short" }), "unavailable"],
  ] as const) {
    const failed = harness({ "sec-fetch-site": "same-origin" }, { login: response });
    assert.equal(await login(failed.request, form({ email: "reader@example.test", password: "x" })), result);
    assert.equal(failed.sets.length, 0);
  }
});

test("logout clears the cookie only after Go revoked the session", async () => {
  const revoked = harness({ origin }, { logout: new Response(null, { status: 204 }) }, token);
  assert.equal(await logout(revoked.request), null);
  assert.deepEqual(revoked.calls, [{ operation: "logout", method: "POST", data: undefined, token }]);
  assert.equal(revoked.store.has(sessionCookie), false);

  const failed = harness({ origin }, { logout: new Response(null, { status: 503 }) }, token);
  assert.equal(await logout(failed.request), "unavailable");
  assert.equal(failed.store.get(sessionCookie), token);
});

test("a password change rotates the cookie to the new session", async () => {
  const changed = harness({ origin }, { "password/change": tokenResponse(rotated) }, token);
  assert.equal(await changePassword(changed.request, form({ currentPassword: "old-password-1", password: "new-password-12" })), "changed");
  assert.equal(changed.calls[0].token, token);
  assert.equal(changed.store.get(sessionCookie), rotated);

  const wrong = harness({ origin }, { "password/change": new Response(null, { status: 401 }) }, token);
  assert.equal(await changePassword(wrong.request, form({ currentPassword: "wrong", password: "new-password-12" })), "invalid");
  assert.equal(wrong.store.get(sessionCookie), token);

  const signedOut = harness({ origin }, {});
  assert.equal(await changePassword(signedOut.request, form({ currentPassword: "a", password: "b" })), "invalid");
  assert.equal(signedOut.calls.length, 0);
});

test("deletion needs the checkbox, keeps the newsletter by default and clears the cookie only on 204", async () => {
  const unchecked = harness({ origin }, { delete: new Response(null, { status: 204 }) }, token);
  assert.equal(await deleteAccount(unchecked.request, form({ currentPassword: "old-password-1" })), "invalid");
  assert.equal(unchecked.calls.length, 0);

  const kept = harness({ origin }, { delete: new Response(null, { status: 204 }) }, token);
  assert.equal(await deleteAccount(kept.request, form({ currentPassword: "old-password-1", confirm: "yes" })), null);
  assert.deepEqual(kept.calls[0].data, { currentPassword: "old-password-1", confirm: true, unsubscribeNewsletter: false });
  assert.equal(kept.store.has(sessionCookie), false);

  const unsubscribed = harness({ origin }, { delete: new Response(null, { status: 204 }) }, token);
  await deleteAccount(unsubscribed.request, form({ currentPassword: "old-password-1", confirm: "yes", newsletter: "unsubscribe" }));
  assert.equal(unsubscribed.calls[0].data?.unsubscribeNewsletter, true);

  for (const [status, result] of [[401, "invalid"], [429, "limited"], [503, "unavailable"]] as const) {
    const failed = harness({ origin }, { delete: new Response(null, { status }) }, token);
    assert.equal(await deleteAccount(failed.request, form({ currentPassword: "old-password-1", confirm: "yes" })), result);
    assert.equal(failed.store.get(sessionCookie), token);
  }
});

test("a refresh Go rejects clears the cookie; a live one keeps it", async () => {
  const live = harness({ origin }, { session: new Response(null, { status: 204 }) }, token);
  await refresh(live.request);
  assert.equal(live.store.get(sessionCookie), token);

  const dead = harness({ origin }, { session: new Response(null, { status: 401 }) }, token);
  await refresh(dead.request);
  assert.equal(dead.store.has(sessionCookie), false);

  const outage = harness({ origin }, { session: new Response(null, { status: 503 }) }, token);
  await refresh(outage.request);
  assert.equal(outage.store.get(sessionCookie), token);
});

// #234: Go writes the email in the reader's interface language, and falls back
// to pt-BR for a missing or unknown cookie.
test("email requests carry the interface language", async () => {
  const accepted = { register: new Response(null, { status: 202 }), "password/request-reset": new Response(null, { status: 202 }) };
  for (const [cookie, expected] of [["en", "en"], ["es", "es"], ["fr", "pt-BR"], [undefined, "pt-BR"]] as const) {
    const { request, calls } = harness({ origin }, accepted, undefined, cookie ? { [languageCookie]: cookie } : {});
    assert.equal(await register(request, form({ email: "reader@example.test" })), "sent");
    assert.equal(await requestReset(request, form({ email: "reader@example.test" })), "reset-sent");
    assert.deepEqual(calls.map((call) => call.data?.locale), [expected, expected]);
  }
});

// #235: Go answers 422 for a password found in known breaches.
test("a breached password is reported as such", async () => {
  const refused = { verify: new Response(null, { status: 422 }), "password/reset": new Response(null, { status: 422 }), "password/change": new Response(null, { status: 422 }) };
  const { request } = harness({ origin }, refused, token);
  const input = form({ token, password: "a long enough password", currentPassword: "current password" });
  assert.equal(await verify(request, input), "breached");
  assert.equal(await reset(request, input), "breached");
  assert.equal(await changePassword(request, input), "breached");
});
