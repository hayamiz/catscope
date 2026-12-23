import { test, expect, Page } from "@playwright/test";
import { uploadBaseURL } from "../upload-server";

// Both pages point the browser at the favicon with <link rel="icon">, so it
// does not request /favicon.ico, which catscope answers with 404 (401 before
// login with a password).

const faviconPath = "/assets/icons/favicon.svg";

// watchFaviconIco records the failed /favicon.ico requests that the page
// makes, as failed responses and as console errors that name favicon.ico.
function watchFaviconIco(page: Page): string[] {
  const failures: string[] = [];
  page.on("response", (res) => {
    if (new URL(res.url()).pathname === "/favicon.ico" && res.status() >= 400) {
      failures.push(`${res.status()} ${res.url()}`);
    }
  });
  page.on("console", (msg) => {
    if (msg.type() === "error" && msg.text().includes("favicon.ico")) {
      failures.push(msg.text());
    }
  });
  return failures;
}

// expectFavicon checks that the open page links the favicon and that the
// linked URL is served as SVG with the page's cookies.
async function expectFavicon(page: Page) {
  const link = page.locator('head link[rel="icon"]');
  await expect(link).toHaveCount(1);
  await expect(link).toHaveAttribute("href", faviconPath);
  await expect(link).toHaveAttribute("type", "image/svg+xml");

  const href = (await link.getAttribute("href")) || "";
  const res = await page.request.get(new URL(href, page.url()).href);
  expect(res.status()).toBe(200);
  expect(res.headers()["content-type"]).toBe("image/svg+xml");
  expect((await res.text()).startsWith("<svg")).toBe(true);
}

test.describe("Favicon", () => {
  test("main page links the favicon", async ({ page }) => {
    const failures = watchFaviconIco(page);
    await page.goto("/");
    await expect(page.locator("#file-tree .dir-entry").first()).toBeVisible({ timeout: 5000 });

    await expectFavicon(page);
    // Headless Chromium may not request a favicon at all, so this only
    // backs up the checks on the link above.
    expect(failures).toEqual([]);
  });

  test("login page links the favicon before login", async ({ page }) => {
    // The --no-password server redirects /login to /, so the login page is
    // opened on the upload test server. The page fixture is a new context
    // without a session cookie, and the test never sends POST /login, so
    // the server counts no failed login.
    const failures = watchFaviconIco(page);
    await page.goto(`${uploadBaseURL}/login`);
    await expect(page.locator("#login-form")).toBeVisible();

    await expectFavicon(page);
    expect(failures).toEqual([]);
  });
});
