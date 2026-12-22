import { test, expect, Page, Locator } from "@playwright/test";

// Scripts in untrusted HTML, XHTML, XML and SVG files must never run with
// catscope's origin (ticket #0042, doc/SPEC.md Section 4.6). Each fixture in
// e2e/testdata/active-content/ first requests a URL with "pwned=<kind>",
// then sets window.top.__pwned. The tests watch for both.
const DIR = "active-content";

// watchPwned records the requests that a fixture's script would make (an
// attempt is enough: it means that the script ran), and the requests to the
// tracker host of link.md that reach the network. Chromium also reports a
// request that the Content-Security-Policy blocks, so the tracker is watched
// with a route, which sees only requests that are actually sent.
async function watchPwned(page: Page): Promise<string[]> {
  const hits: string[] = [];
  page.on("request", (req) => {
    if (req.url().includes("pwned=")) hits.push(req.url());
  });
  await page.route("http://tracker.invalid/**", (route) => {
    hits.push(route.request().url());
    return route.abort();
  });
  return hits;
}

// Scripts run while the document is parsed; this leaves time for the
// request events of a script that did run to arrive.
async function settle(page: Page) {
  await page.waitForTimeout(500);
}

async function topPwned(page: Page): Promise<unknown> {
  return page.evaluate(() => (window as unknown as { __pwned?: string }).__pwned);
}

function treeRow(page: Page, p: string): Locator {
  return page.locator(`#file-tree .dir-entry[data-path="${p}"]`);
}

async function openPreview(page: Page, name: string): Promise<Locator> {
  await page.goto("/");
  await treeRow(page, DIR).locator(".name").click();
  await treeRow(page, `${DIR}/${name}`).locator(".name").click();
  const win = page.locator(".preview-window");
  await expect(win).toBeVisible();
  return win;
}

test.describe("Active content in previewed and opened files", () => {
  for (const ext of ["html", "htm", "shtml", "xml", "xhtml"]) {
    test(`evil.${ext} in the raw preview shows its source and runs no script`, async ({
      page,
    }) => {
      const hits = await watchPwned(page);
      const win = await openPreview(page, `evil.${ext}`);
      const frame = page.frameLocator(".preview-window iframe");
      // :root also exists when an XML file is rendered as a document.
      await expect(frame.locator(":root")).toBeAttached();
      await settle(page);
      expect(hits).toEqual([]);
      expect(await topPwned(page)).toBeUndefined();

      // The source is shown as text (tags included), and the iframe is
      // sandboxed as well.
      const body = frame.locator("body");
      await expect(body).toContainText(/<\/(h:)?script>/);
      await expect(body).toContainText(`pwned=${ext}`);
      await expect(win.locator(".preview-content iframe")).toHaveAttribute(
        "sandbox",
        "allow-same-origin",
      );
    });
  }

  for (const ext of ["html", "htm", "shtml", "xml", "xhtml"]) {
    test(`/file/evil.${ext} opened in a tab runs no script`, async ({ page }) => {
      const hits = await watchPwned(page);
      const res = await page.goto(`/file/${DIR}/evil.${ext}`);
      await settle(page);
      expect(hits).toEqual([]);
      expect(res!.headers()["content-security-policy"]).toContain(
        "sandbox allow-same-origin",
      );
      expect(res!.headers()["x-content-type-options"]).toBe("nosniff");
    });
  }

  test("/file/evil.html opened in a tab is still rendered as a page", async ({
    page,
  }) => {
    await page.goto(`/file/${DIR}/evil.html`);
    await expect(page.locator("h1#report")).toHaveText("Report");
  });

  test("/file/evil.svg opened in a tab is rendered and runs no script", async ({
    page,
  }) => {
    const hits = await watchPwned(page);
    const res = await page.goto(`/file/${DIR}/evil.svg`);
    expect(res!.headers()["content-type"]).toBe("image/svg+xml");
    await expect(page.locator("rect#box")).toBeAttached();
    await settle(page);
    expect(hits).toEqual([]);
  });

  test("/preview/evil.svg opened in a tab runs no script", async ({ page }) => {
    const hits = await watchPwned(page);
    await page.goto(`/preview/${DIR}/evil.svg`);
    await expect(page.locator("rect#box")).toBeAttached();
    await settle(page);
    expect(hits).toEqual([]);
  });

  test("a Markdown relative link to an HTML file runs no script when clicked", async ({
    page,
  }) => {
    const hits = await watchPwned(page);
    const win = await openPreview(page, "link.md");
    await win.locator(".render-toggle").click();
    const iframe = win.locator(".preview-content iframe");
    await expect(iframe).toHaveAttribute("src", new RegExp(`^/render/${DIR}/link\\.md`));

    const frame = page.frameLocator(".preview-window iframe");
    const link = frame.locator("a", { hasText: "report" });
    await expect(link).toBeVisible();
    // The relative link navigates inside the iframe.
    await expect(link).not.toHaveAttribute("target", "_blank");
    await link.click();
    await expect(frame.locator("h1#report")).toHaveText("Report");
    const navigated = page.frames().find((f) => f.url().includes(`/file/${DIR}/evil.html`));
    expect(navigated).toBeTruthy();

    await settle(page);
    expect(hits).toEqual([]);
    expect(await topPwned(page)).toBeUndefined();
    await expect(iframe).toHaveAttribute(
      "sandbox",
      "allow-same-origin allow-popups allow-popups-to-escape-sandbox",
    );
  });

  test("an external image in Markdown is not loaded", async ({ page }) => {
    const hits = await watchPwned(page);
    const win = await openPreview(page, "link.md");
    await win.locator(".render-toggle").click();
    const frame = page.frameLocator(".preview-window iframe");
    await expect(frame.locator("h1")).toHaveText("Links");
    await expect(frame.locator('img[alt="tracker"]')).toBeAttached();
    await settle(page);
    expect(hits).toEqual([]);
  });

  test("the injected font still loads in a sandboxed text preview", async ({
    page,
  }) => {
    await page.goto("/");
    await page.locator(".dir-entry .name", { hasText: "hello.txt" }).click();
    await page.waitForFunction(() => {
      const f = document.querySelector(
        ".preview-window iframe",
      ) as HTMLIFrameElement | null;
      return !!f?.contentDocument?.getElementById("catscope-font-style");
    });
    const status = await page.evaluate(async () => {
      const f = document.querySelector(".preview-window iframe") as HTMLIFrameElement;
      try {
        const faces = await f.contentDocument!.fonts.load('16px "Fira Code"');
        return faces.map((face) => face.status).join(",");
      } catch (e) {
        return `error: ${e}`;
      }
    });
    expect(status).toBe("loaded");
  });

  test("a PDF preview has no sandbox, in the iframe or in the response", async ({
    page,
  }) => {
    const win = await openPreview(page, "doc.pdf");
    const iframe = win.locator(".preview-content iframe");
    await expect(iframe).toHaveAttribute("src", new RegExp(`^/preview/${DIR}/doc\\.pdf`));
    await expect(iframe).not.toHaveAttribute("sandbox", /.*/);

    const res = await page.request.get(`/preview/${DIR}/doc.pdf`);
    expect(res.headers()["content-type"]).toBe("application/pdf");
    expect(res.headers()["x-content-type-options"]).toBe("nosniff");
    expect(res.headers()["content-security-policy"]).toBeUndefined();
  });
});
