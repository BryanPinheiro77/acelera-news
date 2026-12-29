import { test as base } from "@playwright/test";

export { expect } from "@playwright/test";

// The API limits reads per client address, as in production. Without a
// forwarded address the whole suite shares one bucket and later tests see
// 429s, so every test reads as its own client. The address is only a limiter
// key here; production takes it from the reverse proxy. Tests that open their
// own browser context pass clientAddress in its extraHTTPHeaders.
let count = 0;
export const test = base.extend<{ clientAddress: string }>({
  clientAddress: [async ({ context }, use, info) => {
    count += 1;
    const address = `10.${info.workerIndex % 250}.${Math.floor(count / 250) % 250}.${count % 250 + 1}`;
    await context.setExtraHTTPHeaders({ "X-Forwarded-For": address });
    await use(address);
  }, { auto: true }],
});
