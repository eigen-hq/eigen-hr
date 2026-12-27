// The people of the example bakery, each in a browser of their own. Every
// file has a bakery to itself (playwright.config.ts): what one walk changes,
// no other one meets.
import { byKeys } from "@cell/ui/a11y";
import { expect, test as base, type Page } from "@playwright/test";

type As = (who: string, width?: number) => Promise<Page>;
export const test = base.extend<{ as: As }>({
  as: async ({ browser, baseURL }, use) => {
    // KEYS=1 npm run e2e: the same walks without a mouse, for who only listens.
    if (process.env.KEYS) await byKeys(browser);
    const wrong: string[] = [];
    await use(async (who, width = 1280) => {
      const c = await browser.newContext({ baseURL, viewport: { width, height: width < 500 ? 844 : 900 } });
      if (who) await c.addCookies([{ name: "as", value: who, url: baseURL! }]);
      const p = await c.newPage(), text = p.getByText.bind(p);
      // What is said aloud stands in a hidden place for a moment, too. A walk looks for what one sees.
      p.getByText = (...what) => text(...what).and(p.locator(":not(.vh)"));
      p.on("pageerror", (e) => wrong.push(`${e.message} ${p.url()} ${(e.stack ?? "").slice(0, 600)}`));
      p.on("console", (m) => m.type() === "error" && !/status of 4\d\d|ERR_INTERNET_DISCONNECTED/.test(m.text()) && wrong.push(m.text()));
      return p;
    });
    expect(wrong).toEqual([]);
  },
});
export { expect };

/** A day as the bakery counts them, today and n days on, whatever clock the machine goes by. */
export const day = (n = 0) => new Date(Date.parse(new Date().toLocaleDateString("sv", { timeZone: "Europe/Berlin" })) + n * 864e5).toISOString().slice(0, 10);

/** Opens what the start page folds: a long day after a few, and what has time. */
export async function unfold(p: Page) {
  await p.locator("article").or(p.getByRole("heading", { name: "Nichts wartet auf dich." })).first().waitFor();
  for (const name of [/weitere zeigen/, /^Das hat Zeit/]) {
    const more = p.getByRole("button", { name });
    if ((await more.count()) && (await more.getAttribute("aria-expanded")) !== "true") await more.click();
  }
}
