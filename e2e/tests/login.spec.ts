import { test, expect, Page, Route } from "@playwright/test";
import { uploadBaseURL } from "../upload-server";

// The login page is only served by a server with password authentication
// (the --no-password server redirects GET /login to /), so these tests open
// it on the upload test server. Every POST /login is answered by page.route,
// so no attempt reaches that server: it never counts a failure, and the
// upload tests running next to these can still log in.

const loginURL = `${uploadBaseURL}/login`;

type FakeResponse = {
  status: number;
  headers?: Record<string, string>;
  body: Record<string, unknown>;
};

// fakeLogin answers every POST /login with the next response of responses
// (the last one repeats) and returns the list of request bodies received.
async function fakeLogin(page: Page, responses: FakeResponse[]): Promise<unknown[]> {
  const received: unknown[] = [];
  await page.route(loginURL, async (route: Route) => {
    if (route.request().method() !== "POST") {
      await route.continue();
      return;
    }
    received.push(route.request().postDataJSON());
    const res = responses[Math.min(received.length - 1, responses.length - 1)];
    await route.fulfill({
      status: res.status,
      headers: res.headers,
      contentType: "application/json",
      body: JSON.stringify(res.body),
    });
  });
  return received;
}

// openLoginPage opens the login page with a paused fake clock, so that the
// countdown advances only through page.clock.runFor.
async function openLoginPage(page: Page) {
  await page.clock.install({ time: new Date("2026-12-21T10:00:00Z") });
  await page.goto(loginURL);
  await page.clock.pauseAt(new Date("2026-12-21T11:00:00Z"));
  await expect(page.locator("#login-form button")).toBeEnabled();
}

async function submit(page: Page, password = "not-the-password") {
  await page.locator("#login-password").fill(password);
  await page.locator("#login-form button").click();
}

function countdownText(seconds: number): string {
  return `Too many failed attempts. Try again in ${seconds} s.`;
}

test.describe("Login rate limit", () => {
  test("429 counts down with the Login button disabled, then restores it", async ({ page }) => {
    const received = await fakeLogin(page, [
      {
        status: 429,
        headers: { "Retry-After": "3" },
        body: { error: "too many failed login attempts", retryAfter: 3 },
      },
    ]);
    await openLoginPage(page);
    const error = page.locator("#login-error");
    const button = page.locator("#login-form button");

    await submit(page);
    await expect(error).toBeVisible();
    await expect(error).toHaveText(countdownText(3));
    await expect(button).toBeDisabled();
    expect(received).toHaveLength(1);
    expect(received[0]).toHaveProperty("passwordHash");

    // Enter does not submit while the button is disabled.
    await page.locator("#login-password").press("Enter");

    await page.clock.runFor(1000);
    await expect(error).toHaveText(countdownText(2));
    await expect(button).toBeDisabled();
    await page.clock.runFor(1000);
    await expect(error).toHaveText(countdownText(1));
    await page.clock.runFor(999);
    await expect(error).toHaveText(countdownText(1));
    await expect(button).toBeDisabled();

    await page.clock.runFor(1);
    await expect(error).toBeHidden();
    await expect(error).toHaveText("");
    await expect(button).toBeEnabled();
    expect(received).toHaveLength(1);

    // The form submits again after the countdown.
    await submit(page);
    await expect(error).toHaveText(countdownText(3));
    expect(received).toHaveLength(2);
  });

  test("429 with only the Retry-After header counts down from its value", async ({ page }) => {
    await fakeLogin(page, [
      {
        status: 429,
        headers: { "Retry-After": "2" },
        body: { error: "too many failed login attempts" },
      },
    ]);
    await openLoginPage(page);
    const error = page.locator("#login-error");
    const button = page.locator("#login-form button");

    await submit(page);
    await expect(error).toHaveText(countdownText(2));
    await expect(button).toBeDisabled();
    await page.clock.runFor(2000);
    await expect(error).toBeHidden();
    await expect(button).toBeEnabled();
  });

  test("401 with retryAfter starts the countdown instead of Invalid password", async ({ page }) => {
    await fakeLogin(page, [
      {
        status: 401,
        headers: { "Retry-After": "1" },
        body: { error: "invalid password", retryAfter: 1 },
      },
    ]);
    await openLoginPage(page);
    const error = page.locator("#login-error");
    const button = page.locator("#login-form button");

    await submit(page);
    await expect(error).toHaveText(countdownText(1));
    await expect(button).toBeDisabled();
    await page.clock.runFor(1000);
    await expect(error).toBeHidden();
    await expect(button).toBeEnabled();
  });

  const plainFailures: { name: string; response: FakeResponse }[] = [
    { name: "401 without retryAfter", response: { status: 401, body: { error: "invalid password" } } },
    { name: "400", response: { status: 400, body: { error: "invalid request" } } },
  ];
  for (const { name, response } of plainFailures) {
    test(`${name} shows Invalid password and keeps the button enabled`, async ({ page }) => {
      await fakeLogin(page, [response]);
      await openLoginPage(page);
      const error = page.locator("#login-error");

      await submit(page);
      await expect(error).toBeVisible();
      await expect(error).toHaveText("Invalid password");
      await expect(page.locator("#login-form button")).toBeEnabled();
      await page.clock.runFor(5000);
      await expect(error).toHaveText("Invalid password");
    });
  }
});
