import { test, expect } from "@playwright/test";

// Returns the font-family declaration of the "body, pre" rule in the CSS that
// the app injects into a preview iframe.
function bodyFamily(css: string): string {
  const m = css.match(/body, pre \{ font-family: ([^;]*);/);
  return m ? m[1] : "";
}

test.describe("Font Selector", () => {
  test("font selector dropdown exists in header", async ({ page }) => {
    await page.goto("/");
    const fontSelector = page.locator("#font-selector");
    await expect(fontSelector).toBeVisible();
  });

  test("dropdown has 3 options: Fira Code, Ubuntu Mono, Victor Mono", async ({
    page,
  }) => {
    await page.goto("/");
    const options = page.locator("#font-selector option");
    await expect(options).toHaveCount(3);

    const values = await options.allTextContents();
    expect(values).toEqual(["Fira Code", "Ubuntu Mono", "Victor Mono"]);
  });

  test("default selected value is Fira Code", async ({ page }) => {
    await page.goto("/");
    const fontSelector = page.locator("#font-selector");
    await expect(fontSelector).toHaveValue("Fira Code");
  });

  test("changing to Ubuntu Mono updates --catscope-mono-font CSS variable", async ({
    page,
  }) => {
    await page.goto("/");
    const fontSelector = page.locator("#font-selector");

    await fontSelector.selectOption("Ubuntu Mono");

    // Check that the CSS variable on :root contains "Ubuntu Mono"
    const fontValue = await page.evaluate(() => {
      return getComputedStyle(document.documentElement)
        .getPropertyValue("--catscope-mono-font")
        .trim();
    });

    expect(fontValue).toContain("Ubuntu Mono");
  });

  test("font change applies to already-open preview windows", async ({
    page,
  }) => {
    await page.goto("/");

    // Open a text file by clicking its name in the file tree
    await page.locator(".dir-entry .name", { hasText: "hello.txt" }).click();

    // Wait for the preview window and its iframe to load
    const previewWindow = page.locator(".preview-window").first();
    await expect(previewWindow).toBeVisible();
    const iframe = previewWindow.locator("iframe");
    await iframe.waitFor({ state: "attached" });

    // Wait for the app to inject the font <style> into the iframe document.
    // ElementHandle.waitForSelector only searches descendants of the <iframe>
    // element, so inspect its contentDocument explicitly.
    await page.waitForFunction(() => {
      const f = document.querySelector(
        ".preview-window iframe",
      ) as HTMLIFrameElement | null;
      return !!f?.contentDocument?.getElementById("catscope-font-style");
    });

    // Verify initial font is Fira Code
    const initialFont = await iframe.evaluate((el: HTMLIFrameElement) => {
      const style = el.contentDocument?.getElementById("catscope-font-style");
      return style?.textContent || "";
    });
    expect(bodyFamily(initialFont)).toContain("Fira Code");

    // Change the font to Ubuntu Mono
    const fontSelector = page.locator("#font-selector");
    await fontSelector.selectOption("Ubuntu Mono");

    // Verify the iframe's injected style now reflects Ubuntu Mono
    const updatedFont = await iframe.evaluate((el: HTMLIFrameElement) => {
      const style = el.contentDocument?.getElementById("catscope-font-style");
      return style?.textContent || "";
    });
    expect(updatedFont).toContain("Ubuntu Mono");
    // The injected CSS also holds every @font-face rule, so check only the
    // font-family declaration of the body rule.
    expect(bodyFamily(updatedFont)).toContain("Ubuntu Mono");
    expect(bodyFamily(updatedFont)).not.toContain("Fira Code");

    // Change again to Victor Mono to confirm repeated changes work
    await fontSelector.selectOption("Victor Mono");

    const finalFont = await iframe.evaluate((el: HTMLIFrameElement) => {
      const style = el.contentDocument?.getElementById("catscope-font-style");
      return style?.textContent || "";
    });
    expect(finalFont).toContain("Victor Mono");
    expect(bodyFamily(finalFont)).toContain("Victor Mono");
    expect(bodyFamily(finalFont)).not.toContain("Ubuntu Mono");
  });
});
