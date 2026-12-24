import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "./fixtures";
import { languageCookie } from "../src/lib/i18n/locales";

const fictionalTitle = /^Synthetic publication \d+ —/;

test("paginates the public feed without exposing the withheld candidate", async ({ page }) => {
  await page.goto("/feed");
  const titles = page.getByRole("main").getByRole("link", { name: fictionalTitle });
  await expect(titles).toHaveCount(20);
  await expect(page.getByText("Tradução indisponível", { exact: true })).toHaveCount(20);
  await page.getByRole("button", { name: "Carregar mais publicações" }).click();
  await expect(titles).toHaveCount(28);
  const links = await titles.evaluateAll((items) => items.map((item) => item.getAttribute("href")));
  expect(new Set(links).size).toBe(28);
  await expect(page.getByRole("link", { name: /^Synthetic publication 43 —/ })).toHaveCount(0);
});

test("shows a stored translation with its language and keeps the original source link", async ({ context, page, baseURL }) => {
  await context.addCookies([{ name: languageCookie, value: "es", url: baseURL! }]);
  await page.route("**/api/articles?area=news&order=date", async (route) => {
    const response = await route.fetch();
    expect(response.ok()).toBe(true);
    const document = await response.json();
    expect(document.reading_language).toBe("es");
    const [first, waiting, ...others] = document.items;
    await route.fulfill({ response, json: {
      ...document,
      items: [{ ...first, reading: {
        status: "translated", display_language: "es", translation_kind: "machine",
        content: { title: "Título sintético para la prueba", summary: "Traducción ficticia para la prueba." },
      } }, { ...waiting, reading: { status: "queued", display_language: "en" } }, ...others],
    } });
  });
  await page.goto("/feed");
  const card = page.locator(".article-row").first();
  await expect(card.getByRole("heading", { name: "Título sintético para la prueba" })).toHaveAttribute("lang", "es");
  await expect(card.getByText("Traducción ficticia para la prueba.")).toHaveAttribute("lang", "es");
  await expect(card.getByText("Traducción por IA")).toBeVisible();
  await expect(card.getByRole("link", { name: /fuente/i })).toHaveAttribute(
    "href", "https://www.infoq.com/news/synthetic-ui-fixture-42/",
  );
  const queued = page.locator(".article-row").nth(1);
  await expect(queued.getByText("Traducción en cola", { exact: true })).toBeVisible();
  await expect(queued.getByRole("heading", { name: fictionalTitle })).toHaveAttribute("lang", "en");
  await expect(page.getByText("Traducción no disponible", { exact: true })).toHaveCount(18);
  await page.unroute("**/api/articles?area=news&order=date");
  const cardLink = await card.getByRole("heading").getByRole("link").getAttribute("href");
  // This production build is served over loopback HTTP in CI. Exercise the
  // saved preference without relying on WebKit accepting a Secure Set-Cookie.
  await context.addCookies([{ name: languageCookie, value: "en", url: baseURL! }]);
  await page.reload();
  await expect(page.getByRole("heading", { name: "News", exact: true })).toBeVisible();
  await expect(card.getByRole("heading", { name: /^Synthetic publication 42 —/ })).toHaveAttribute("lang", "en");
  expect(await card.getByRole("heading").getByRole("link").getAttribute("href")).toBe(cardLink);
  await expect(page.getByText("Translation unavailable", { exact: true })).toHaveCount(0);
});

test("opens a filtered paper and reads its admitted original summary", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.emulateMedia({ colorScheme: "dark", reducedMotion: "reduce" });
  await page.goto("/topics/security?area=papers");
  const titles = page.getByRole("main").getByRole("link", { name: fictionalTitle });
  await expect(titles).toHaveCount(7);
  await expect(titles.first()).toContainText("Synthetic publication 38");
  const title = await titles.first().innerText();
  await page.route(/\/api\/articles\/\d+\/reading$/, async (route) => {
    const response = await route.fetch();
    expect(response.ok()).toBe(true);
    await route.fulfill({ response, json: {
      ...await response.json(),
      status: "queued",
      reason: "translation_queued",
    } });
  });
  await titles.first().click();
  await expect(page.getByText("A tradução para este idioma está na fila.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Verificar novamente" })).toBeVisible();
  await page.getByRole("button", { name: "Ler original aqui" }).click();
  await expect(page.getByRole("heading", { name: title })).toBeVisible();
  await expect(page.getByText(/Fictional publication for local discovery tests/)).toBeVisible();
  await expect(page.getByRole("link", { name: /Abrir fonte original/ })).toHaveAttribute(
    "href",
    "https://www.infoq.com/news/synthetic-ui-fixture-38/",
  );
  const results = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21aa"]).analyze();
  expect(results.violations).toEqual([]);
});

test("reads a complete abstract with separate attribution and preserves the original alternative", async ({ page }) => {
  const originalAbstract = "Synthetic original scientific abstract. We do not claim causality. [7] n=128; E=mc^2.";
  const translatedAbstract = "Abstract científico sintético. Não afirmamos causalidade. [7] n=128; E=mc^2.";
  let requests = 0;
  await page.route(/\/api\/articles\/38\/reading(?:\?.*)?$/, async (route) => {
    requests++;
    const original = new URL(route.request().url()).searchParams.get("choice") === "original";
    await route.fulfill({ json: {
      id: 38, source_name: "Synthetic research fixture", original_url: "https://example.invalid/abstract",
      original_title: "Synthetic scientific title", original_language: "en", author: "Synthetic Author",
      published_at: null, source_updated_at: null, content_version: 1, scope: "research_abstract",
      status: original ? "original" : requests === 1 ? "pending" : "translated",
      reason: original ? "original_requested" : "synthetic_state", target_language: original ? "en" : "pt-BR",
      display_language: original ? "en" : requests === 1 ? "" : "pt-BR", original_available: true,
      translation_kind: original || requests === 1 ? "" : "machine",
      content: !original && requests === 1 ? null : { title: "Synthetic scientific title", summary: "" },
      ...(!original && requests === 1 ? {} : { research: {
        id: "2612.00001", version: 1, abstract: original ? originalAbstract : translatedAbstract,
        authors: ["Synthetic Author"], creator: "", categories: ["cs.AI"], license_url: "", announced_at: null, review_status: "unknown",
      } }),
    } });
  });
  await page.goto("/articles/38");
  await expect(page.getByRole("button", { name: "Verificar novamente" })).toBeVisible();
  await page.getByRole("button", { name: "Verificar novamente" }).click();
  await expect(page.locator(".reading-prose")).toHaveText(translatedAbstract);
  await expect(page.locator(".reading-scope")).toHaveText("Abstract traduzido");
  await expect(page.locator(".reading-prose")).toHaveAttribute("lang", "pt-BR");
  await expect(page.getByRole("heading", { level: 1 })).toHaveAttribute("lang", "en");
  await expect(page.locator(".reading-label")).toContainText("Tradução por IA");
  // English is this paper's original language, so it reads the original.
  await page.locator('.language-switch button[lang="en"]').click();
  await expect(page.locator('.language-switch button[lang="en"]')).toHaveAttribute("aria-pressed", "true");
  await expect(page.locator(".reading-prose")).toHaveText(originalAbstract);
  await expect(page.locator(".reading-scope")).toHaveText("Abstract original");
  await expect(page.locator(".reading-label")).toHaveCount(0);
  for (const width of [390, 1440]) {
    await page.setViewportSize({ width, height: 900 });
    for (const colorScheme of ["dark", "light"] as const) {
      await page.emulateMedia({ colorScheme });
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
    }
  }
});

test("searches published stories from the feed and keeps the query in the URL", async ({ page }) => {
  await page.goto("/feed");
  const search = page.getByRole("search");
  await search.getByRole("searchbox", { name: "Pesquisar notícias e papers" }).fill("publication 07");
  await search.getByRole("button", { name: "Pesquisar" }).click();
  await expect(page).toHaveURL(/\/feed\?q=publication\+07$/);
  await expect(page.getByRole("heading", { level: 1 })).toContainText("publication 07");
  const titles = page.getByRole("main").getByRole("link", { name: fictionalTitle });
  await expect(titles).toHaveCount(1);
  await expect(titles.first()).toHaveText(/^Synthetic publication 07 —/);
  await page.goto("/feed?q=nonexistentword");
  await expect(page.getByRole("heading", { name: "Nada encontrado." })).toBeVisible();
  await page.getByRole("link", { name: "Limpar pesquisa" }).click();
  await expect(page).toHaveURL(/\/feed$/);
  await expect(titles).toHaveCount(20);
});

test("labels whether news was confirmed by other sources or only reported by its outlet", async ({ page }) => {
  await page.goto("/feed");
  const newest = page.locator(".article-row").first();
  await expect(newest.getByRole("heading", { name: /^Synthetic publication 42 —/ })).toBeVisible();
  await expect(newest.getByText("Confirmada por outras fontes", { exact: true })).toBeVisible();
  await expect(page.getByText(/^Reportada por /)).toHaveCount(0);
  await page.goto("/articles/1");
  await expect(page.getByRole("heading", { level: 1, name: /^Synthetic publication 01 —/ })).toBeVisible();
  await expect(page.getByText("Reportada por Fictional publisher — UI fixture", { exact: true })).toBeVisible();
  await expect(page.getByText("Confirmada por outras fontes", { exact: true })).toHaveCount(0);
});

test("shows an AI-written full story credited to the pages it was written from", async ({ page }) => {
  await page.goto("/articles/4");
  await expect(page.getByRole("heading", { level: 1, name: /^Synthetic publication 04 —/ })).toBeVisible();
  // The body is written in Portuguese, so it reads before the title has a
  // translation; the title stays in the original and says so.
  await expect(page.getByRole("heading", { level: 2, name: "Matéria completa" })).toBeVisible();
  await expect(page.locator(".reading-prose")).toHaveAttribute("lang", "pt-BR");
  await expect(page.locator(".reading-prose p").first()).toHaveText("Fictional body paragraph one (pt-BR) for UI tests.");
  await expect(page.getByText(/^Título no idioma original: inglês$/i)).toBeVisible();
  await expect(page.getByRole("button", { name: "Ler original aqui" })).toHaveCount(0);
  await page.locator('.language-switch button[lang="en"]').click();
  await expect(page.getByRole("heading", { level: 2, name: "Matéria completa" })).toBeVisible();
  const label = page.locator(".reading-label", { hasText: "Texto gerado por IA a partir de" });
  await expect(label.getByRole("link", { name: /^Fictional publisher — UI fixture/ })).toHaveAttribute("href", "https://www.infoq.com/news/synthetic-ui-fixture-4/");
  await expect(label.getByRole("link", { name: /^registry\.invalid/ })).toHaveAttribute("href", "https://www.registry.invalid/report");
  const prose = page.locator(".reading-prose");
  await expect(prose).toHaveAttribute("lang", "en");
  await expect(prose.locator("p")).toHaveCount(3);
  await expect(prose.locator("p").first()).toHaveText("Fictional body paragraph one (en) for UI tests.");
  await expect(page.getByRole("heading", { name: "Resumo da fonte" })).toHaveCount(0);
  // A story without a body keeps the source summary.
  await page.goto("/articles/1");
  await page.getByRole("button", { name: "Ler original aqui" }).click();
  await expect(page.getByRole("heading", { level: 2, name: "Resumo da fonte" })).toBeVisible();
  await expect(page.getByText("Texto gerado por IA a partir de")).toHaveCount(0);
});

test("labels a translated title apart from a body written in that language", async ({ page }) => {
  await page.route("**/api/articles/4/reading*", async (route) => {
    const response = await route.fetch();
    const document = await response.json();
    await route.fulfill({ response, json: {
      ...document, status: "translated", display_language: "pt-BR", translation_kind: "human", reason: "translation_matched",
      content: { title: "Título sintético traduzido", summary: "Resumo sintético traduzido." },
      body: { language: "pt-BR", paragraphs: ["Parágrafo fictício um.", "Parágrafo fictício dois.", "Parágrafo fictício três."],
        sources: [{ url: "https://www.infoq.com/news/synthetic-ui-fixture-4/", name: "Fictional publisher — UI fixture", role: "original" }] },
    } });
  });
  await page.goto("/articles/4");
  await expect(page.getByRole("heading", { level: 1, name: "Título sintético traduzido" })).toBeVisible();
  await expect(page.getByText(/^Título traduzido por pessoa para português \(Brasil\)$/i)).toBeVisible();
  await expect(page.getByText(/^Tradução humana/)).toHaveCount(0);
  await expect(page.locator(".reading-prose")).toHaveAttribute("lang", "pt-BR");
  await expect(page.locator(".reading-prose p").first()).toHaveText("Parágrafo fictício um.");
});

test("an advisory explanation reads in parts above its record (ADR 0064)", async ({ page }) => {
  await page.route("**/api/articles/4/reading*", async (route) => {
    const response = await route.fetch();
    const document = await response.json();
    await route.fulfill({ response, json: {
      ...document, status: "translated", display_language: "pt-BR", translation_kind: "machine", reason: "translation_matched",
      content: { title: "Falha sintética", summary: "Resumo sintético do registro." },
      body: { kind: "advisory", language: "pt-BR", sections: [1, 2, 3, 3, 4],
        paragraphs: ["Explicação fictícia.", "Produto fictício.", "Risco fictício.", "Mais risco fictício.", "Ação fictícia."],
        sources: [{ url: "https://www.cisa.gov/known-exploited-vulnerabilities-catalog", name: "Fictional catalog — UI fixture", role: "record" }] },
    } });
  });
  await page.goto("/articles/4");
  await expect(page.getByRole("heading", { level: 2, name: "Explicação" })).toBeVisible();
  await expect(page.getByText("Explicação gerada por IA a partir de")).toBeVisible();
  const explanation = page.locator(".reading-prose").first();
  const headings = explanation.locator("h3");
  await expect(headings).toHaveText(["O que é a falha", "Quem é afetado", "Qual é o risco", "O que fazer"]);
  await expect(explanation.locator("p")).toHaveCount(5);
  // The record the explanation comes from still reads below it.
  await expect(page.getByText("Resumo sintético do registro.")).toBeVisible();
});

test("feed offers a way back to the top after a long scroll", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 700 });
  await page.goto("/feed");
  const button = page.getByRole("button", { name: "Voltar ao topo" });
  await expect(page.locator(".back-to-top")).toHaveAttribute("data-visible", "false");
  await expect(button).toHaveCount(0);
  await page.evaluate(() => {
    document.documentElement.style.scrollBehavior = "auto";
    document.body.style.minHeight = "6000px";
  });
  // Real wheel input fires scroll events in every engine.
  await page.mouse.move(700, 400);
  await expect.poll(async () => {
    await page.mouse.wheel(0, 800);
    return page.evaluate(() => window.scrollY);
  }).toBeGreaterThan(1500);
  await expect(button).toBeVisible();
  await button.click();
  await expect.poll(() => page.evaluate(() => window.scrollY)).toBe(0);
  await expect(page.locator("#feed-title")).toBeFocused();
  await expect(page.locator(".back-to-top")).toHaveAttribute("data-visible", "false");
});

test("an open topic panel highlights the hovered destination, not the selected one", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto("/papers");
  const news = page.getByRole("button", { name: /^Notícias/ });
  const papers = page.getByRole("button", { name: /^Papers/ });
  await expect(papers).toHaveAttribute("aria-pressed", "true");
  await news.hover();
  await expect(news).toHaveAttribute("aria-expanded", "true");
  const colors = await page.evaluate(() => [...document.querySelectorAll("nav button[aria-pressed]")].slice(0, 2).map((b) => getComputedStyle(b).color));
  expect(colors[0]).not.toBe(colors[1]);
  await page.mouse.move(700, 600);
  await expect(news).toHaveAttribute("aria-expanded", "false");
});

test("the language switch fits a narrow screen with an original outside the locales", async ({ page }) => {
  await page.route("**/api/articles/4/reading*", async (route) => {
    const response = await route.fetch();
    const document = await response.json();
    await route.fulfill({ response, json: { ...document, original_language: "fr" } });
  });
  await page.setViewportSize({ width: 320, height: 800 });
  await page.goto("/articles/4");
  const original = page.getByRole("button", { name: "Ver original" });
  await expect(original).toBeVisible();
  await expect(page.locator(".language-switch button")).toHaveCount(4);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
  await original.click();
  await expect(original).toHaveAttribute("aria-pressed", "true");
  await expect(original).toBeFocused();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
});

test("rechecks a queued title translation without hiding the body", async ({ page }) => {
  let requests = 0;
  const body = { language: "pt-BR", paragraphs: ["Parágrafo fictício um.", "Parágrafo fictício dois.", "Parágrafo fictício três."],
    sources: [{ url: "https://www.infoq.com/news/synthetic-ui-fixture-4/", name: "Fictional publisher — UI fixture", role: "original" }] };
  await page.route("**/api/articles/4/reading*", async (route) => {
    const response = await route.fetch();
    const document = await response.json();
    requests++;
    await route.fulfill({ response, json: requests === 1
      ? { ...document, status: "queued", reason: "translation_missing", target_language: "pt-BR", display_language: "", translation_kind: "", content: null, body }
      : { ...document, status: "translated", reason: "translation_matched", target_language: "pt-BR", display_language: "pt-BR", translation_kind: "machine",
        content: { title: "Título sintético traduzido", summary: "Resumo sintético traduzido." }, body } });
  });
  await page.goto("/articles/4");
  await expect(page.getByText(/^Título no idioma original: inglês/i)).toBeVisible();
  await page.getByRole("button", { name: "Verificar novamente" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Título sintético traduzido" })).toBeVisible();
  await expect(page.locator(".reading-prose p").first()).toHaveText("Parágrafo fictício um.");
  await expect(page.getByRole("button", { name: "Verificar novamente" })).toHaveCount(0);
});

test("selected topics show under the heading and can be removed one by one", async ({ page }) => {
  await page.goto("/feed?topic=ai&topic=security");
  const active = page.getByRole("list", { name: "Tópicos selecionados" });
  await expect(active.getByRole("button", { name: "Remover tópico: IA" })).toBeVisible();
  await active.getByRole("button", { name: "Remover tópico: Segurança" }).click();
  await expect(page).toHaveURL(/\/topics\/ai$/);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("IA · Notícias");
  await page.getByRole("list", { name: "Tópicos selecionados" }).getByRole("button", { name: "Remover tópico: IA" }).click();
  await expect(page).toHaveURL(/\/feed$/);
  await expect(page.getByRole("list", { name: "Tópicos selecionados" })).toHaveCount(0);
  await expect(page.getByText("Notícias de tecnologia do Brasil e do mundo, com link para a fonte original.")).toBeVisible();
});

test("removing topics in quick succession while navigation is slow keeps both removals", async ({ page }) => {
  await page.goto("/feed?topic=ai&topic=security");
  await expect(page.locator(".article-row").first()).toBeVisible();
  // Delay client navigations so the second removal happens while the first is pending.
  await page.route("**/*", async (route) => {
    if (route.request().headers()["rsc"]) await new Promise((resolve) => setTimeout(resolve, 700));
    await route.continue();
  });
  const active = page.getByRole("list", { name: "Tópicos selecionados" });
  await active.getByRole("button", { name: "Remover tópico: IA" }).click();
  await active.getByRole("button", { name: "Remover tópico: Segurança" }).click();
  await expect(page).toHaveURL(/\/feed$/);
  await expect(page.getByRole("list", { name: "Tópicos selecionados" })).toHaveCount(0);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Notícias");
});

test.describe("card times in the reader's time zone", () => {
  test.use({ timezoneId: "America/Sao_Paulo" });

  test("shows the publication time, and keeps date-only source dates on their day", async ({ page }) => {
    await page.route("**/api/articles?area=news&order=date", async (route) => {
      const response = await route.fetch();
      const document = await response.json();
      const [timed, dateOnly, ...others] = document.items;
      await route.fulfill({ response, json: { ...document, items: [
        { ...timed, published_at: "2026-12-23T23:30:00Z", source_updated_at: null },
        { ...dateOnly, published_at: "2026-12-23T00:00:00Z", source_updated_at: null },
        ...others,
      ] } });
    });
    await page.goto("/feed");
    const rows = page.locator(".article-row");
    // 23:30 UTC is 20:30 in São Paulo (UTC-3).
    await expect(rows.nth(0).locator("time").first()).toHaveText(/23 de dez\. de 2026.*20:30/);
    // A source date without a time stays 23 December instead of 22 December, 21:00.
    await expect(rows.nth(1).locator("time").first()).toHaveText("23 de dez. de 2026");
  });
});

test("names each reading page after its publication and keeps the shared image", async ({ page }) => {
  await page.goto("/articles/4");
  await expect(page).toHaveTitle(/^Synthetic publication 04 — .+ \| Acelera News$/);
  await expect(page.locator('meta[name="description"]')).toHaveAttribute("content", /\S/);
  await expect(page.locator('meta[property="og:title"]')).toHaveAttribute("content", /^Synthetic publication 04 —/);
  await expect(page.locator('meta[property="og:type"]')).toHaveAttribute("content", "article");
  await expect(page.locator('meta[property="og:image"]')).toHaveAttribute("content", /\/opengraph-image\.png\?/);
  await expect(page.locator('meta[property="og:site_name"]')).toHaveAttribute("content", "Acelera News");
  await expect(page.locator('meta[property="og:locale"]')).toHaveAttribute("content", "pt_BR");
  await expect(page.locator('meta[name="robots"]')).toHaveAttribute("content", /noindex/);
  await expect(page.locator('link[rel="canonical"]')).toHaveAttribute("href", /\/articles\/4$/);
  // An unknown publication keeps the generic reading title.
  await page.goto("/articles/999999");
  await expect(page).toHaveTitle("Leitura: Acelera News");
});

test("says when a story's full text is still being prepared", async ({ page }) => {
  await page.goto("/articles/1");
  await expect(page.getByRole("heading", { level: 1, name: /^Synthetic publication 01 —/ })).toBeVisible();
  await expect(page.getByRole("status").filter({ hasText: "Matéria completa em preparação" })).toBeVisible();
  // A story with its text shows no notice.
  await page.goto("/articles/4");
  await expect(page.getByRole("heading", { level: 2, name: "Matéria completa" })).toBeVisible();
  await expect(page.getByText(/em preparação/)).toHaveCount(0);
});

test("groups another report of the same story under one card and lists it as also in", async ({ page }) => {
  // The grouped report matches a search but is not listed.
  await page.goto("/feed?q=publication%2044");
  await expect(page.getByRole("heading", { name: "Nada encontrado." })).toBeVisible();
  await page.goto("/feed?q=publication%2004");
  const card = page.locator(".article-row", { has: page.getByRole("heading", { name: /^Synthetic publication 04 —/ }) });
  const alsoIn = card.locator(".article-also-in");
  await expect(alsoIn).toContainText("Também em:");
  await expect(alsoIn.getByRole("link", { name: /^Fictional publisher — UI fixture/ })).toHaveAttribute("href", "/articles/44");
  // The grouped report stays readable by its own link and points back.
  await page.goto("/articles/44");
  await expect(page.getByRole("heading", { level: 1, name: /^Synthetic publication 44 —/ })).toBeVisible();
  await expect(page.locator(".article-also-in").getByRole("link")).toHaveAttribute("href", "/articles/4");
  await page.locator(".article-also-in").getByRole("link").click();
  await expect(page.getByRole("heading", { level: 1, name: /^Synthetic publication 04 —/ })).toBeVisible();
});

test("lists recent publications on the reading's topics and hides the list when they fail", async ({ page }) => {
  await page.goto("/articles/4");
  const related = page.getByRole("region", { name: "Leia também" });
  const links = related.getByRole("link");
  await expect(links).toHaveCount(3);
  for (const href of await links.evaluateAll((elements) => elements.map((element) => element.getAttribute("href")))) {
    expect(href).toMatch(/^\/articles\/\d+$/);
    expect(href).not.toBe("/articles/4");
  }
  const [first] = await links.allTextContents();
  await links.first().click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(first);

  await page.route("**/api/articles?*", (route) => route.fulfill({ status: 503, json: { error: "articles_unavailable" } }));
  await page.goto("/articles/4");
  await expect(page.getByRole("heading", { level: 1, name: /^Synthetic publication 04 —/ })).toBeVisible();
  await expect(page.locator(".related-stories")).toHaveCount(0);
});

test("offers sharing by link, by network and by the system sheet when the browser has one", async ({ page, baseURL }) => {
  await page.addInitScript(() => {
    const calls: unknown[] = [];
    Object.assign(window, { shareCalls: calls });
    Object.defineProperty(navigator, "share", { configurable: true, value: async (data: unknown) => { calls.push(data); } });
    Object.defineProperty(navigator, "clipboard", { configurable: true, value: { writeText: async (text: string) => { calls.push(text); } } });
  });
  await page.goto("/articles/4");
  const share = page.getByRole("group", { name: "Compartilhar" });
  const canonical = new URL("/articles/4", baseURL).href;
  await expect(share.getByRole("link", { name: /^LinkedIn/ })).toHaveAttribute("href", `https://www.linkedin.com/sharing/share-offsite/?url=${encodeURIComponent(canonical)}`);
  await expect(share.getByRole("link", { name: /^WhatsApp/ })).toHaveAttribute("target", "_blank");
  await expect(share.getByRole("link", { name: /^X/ })).toHaveAttribute("rel", "noopener noreferrer");
  await share.getByRole("button", { name: "Copiar link" }).click();
  await expect(share.getByRole("status")).toHaveText("Link copiado.");
  await share.getByRole("button", { name: "Mais opções" }).click();
  const calls = await page.evaluate(() => (window as unknown as { shareCalls: unknown[] }).shareCalls);
  expect(calls[0]).toBe(canonical);
  expect(calls[1]).toMatchObject({ url: canonical, title: expect.stringMatching(/^Synthetic publication 04/) });
});

test("hides the system share button when the browser has none", async ({ page }) => {
  await page.addInitScript(() => { Object.defineProperty(navigator, "share", { configurable: true, value: undefined }); });
  await page.goto("/articles/4");
  const share = page.getByRole("group", { name: "Compartilhar" });
  await expect(share.getByRole("button", { name: "Copiar link" })).toBeVisible();
  await expect(share.getByRole("button", { name: "Mais opções" })).toHaveCount(0);
});

test("stays quiet when the system sheet is closed and explains other share failures", async ({ page }) => {
  await page.addInitScript(() => {
    const failures = ["NotAllowedError", "AbortError"];
    Object.defineProperty(navigator, "share", { configurable: true, value: async () => { throw new DOMException("synthetic", failures.shift()); } });
  });
  await page.goto("/articles/4");
  const share = page.getByRole("group", { name: "Compartilhar" });
  const button = share.getByRole("button", { name: "Mais opções" });
  await button.press("Enter");
  await expect(share.getByRole("status")).toHaveText("Não foi possível abrir o compartilhamento. Copie o link.");
  await button.click();
  // An empty live region leaves the accessibility tree, so check the element.
  await expect(share.locator(".reading-share-status")).toBeEmpty();
});

test("related titles render TeX as plain text like the reader", async ({ page }) => {
  await page.route("**/api/articles?*", async (route) => {
    const response = await route.fetch();
    const body = await response.json();
    body.items[0] = { ...body.items[0], title: "Study of $\\ell_1$ methods", reading: { status: "original", display_language: "en" } };
    await route.fulfill({ response, json: body });
  });
  await page.goto("/articles/4");
  const related = page.getByRole("region", { name: "Leia também" });
  await expect(related.getByRole("link").first()).toHaveText("Study of ℓ₁ methods");
});
