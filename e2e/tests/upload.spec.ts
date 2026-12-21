import { test, expect, Page, Locator, JSHandle, Frame } from "@playwright/test";
import * as crypto from "crypto";
import * as fs from "fs";
import * as path from "path";
import {
  maxUploadBytes,
  uploadBaseURL,
  uploadDir,
  uploadPassword,
} from "../upload-server";

// A file to put in a synthetic DataTransfer: content, or a size in bytes
// for a file of zeros.
type FileSpec = { name: string; content?: string; size?: number };

async function login(page: Page) {
  const passwordHash = crypto
    .createHash("sha256")
    .update(uploadPassword)
    .digest("hex");
  const res = await page.request.post(`${uploadBaseURL}/login`, {
    data: { passwordHash },
  });
  expect(res.ok()).toBeTruthy();
}

// makeCaseDir creates a directory of its own for a test under the served
// directory, with the given files ("name/" for a directory), and returns its
// name relative to the served directory.
function makeCaseDir(label: string, files: Record<string, string> = {}): string {
  const name = `${label}-${crypto.randomBytes(3).toString("hex")}`;
  fs.mkdirSync(path.join(uploadDir, name));
  for (const [rel, content] of Object.entries(files)) {
    const p = path.join(uploadDir, name, rel);
    if (rel.endsWith("/")) {
      fs.mkdirSync(p, { recursive: true });
    } else {
      fs.mkdirSync(path.dirname(p), { recursive: true });
      fs.writeFileSync(p, content);
    }
  }
  return name;
}

function served(...parts: string[]): string {
  return path.join(uploadDir, ...parts);
}

function readIfExists(p: string): string | null {
  try {
    return fs.readFileSync(p, "utf-8");
  } catch {
    return null;
  }
}

function treeRow(page: Page, p: string): Locator {
  return page.locator(`#file-tree .dir-entry[data-path="${p}"]`);
}

function treeLi(page: Page, p: string): Locator {
  return page.locator(`#file-tree li[data-path="${p}"]`);
}

async function dataTransfer(
  target: Page | Frame,
  files: FileSpec[],
): Promise<JSHandle<DataTransfer>> {
  return target.evaluateHandle((files) => {
    const dt = new DataTransfer();
    for (const f of files) {
      const body = f.size !== undefined ? new Uint8Array(f.size) : f.content ?? "";
      dt.items.add(new File([body], f.name, { type: "application/octet-stream" }));
    }
    return dt;
  }, files);
}

async function dragOver(locator: Locator, dt: JSHandle<DataTransfer>) {
  await locator.dispatchEvent("dragenter", { dataTransfer: dt });
  await locator.dispatchEvent("dragover", { dataTransfer: dt });
}

async function drop(locator: Locator, dt: JSHandle<DataTransfer>) {
  await dragOver(locator, dt);
  await locator.dispatchEvent("drop", { dataTransfer: dt });
}

const modal = (page: Page) => page.locator("#upload-modal");
const fileRows = (page: Page) => page.locator("#upload-modal .upload-file-row");
const fileRow = (page: Page, name: string) =>
  page.locator("#upload-modal .upload-file-row", {
    has: page.locator(".upload-file-name", { hasText: new RegExp(`^${name.replace(/[.()]/g, "\\$&")}$`) }),
  });

test.describe("File upload", () => {
  test.use({ baseURL: uploadBaseURL });

  test.beforeEach(async ({ page }) => {
    await login(page);
  });

  test("header has an Upload button when upload is enabled", async ({ page }) => {
    await page.goto("/");
    await expect(page.locator("#upload-btn")).toBeVisible();
    await expect(page.locator("body")).toHaveAttribute("data-upload-enabled", "true");
  });

  test("drop on a directory row uploads into it and highlights the saved files", async ({ page }) => {
    const d = makeCaseDir("dir-drop", { "existing.md": "x" });
    await page.goto("/");
    const row = treeRow(page, d);
    await row.waitFor();

    const dt = await dataTransfer(page, [
      { name: "a.txt", content: "AAA" },
      { name: "b.txt", content: "BBB" },
    ]);
    await dragOver(row, dt);
    await expect(treeLi(page, d)).toHaveClass(/upload-drop-target/);
    await expect(page.locator("#upload-drop-label")).toHaveText(`Upload to /${d}/`);
    await row.dispatchEvent("drop", { dataTransfer: dt });

    // Drag feedback is gone after the drop.
    await expect(page.locator("#upload-drop-label")).toBeHidden();
    await expect(treeLi(page, d)).not.toHaveClass(/upload-drop-target/);

    await expect(page.locator(".upload-toast")).toContainText("Uploaded 2 files");
    await expect.poll(() => readIfExists(served(d, "a.txt"))).toBe("AAA");
    expect(readIfExists(served(d, "b.txt"))).toBe("BBB");

    // The directory is expanded and the saved rows are highlighted.
    await expect(treeLi(page, d)).toHaveAttribute("data-opened", "true");
    await expect(treeRow(page, `${d}/a.txt`)).toHaveClass(/upload-saved/);
    await expect(treeRow(page, `${d}/b.txt`)).toHaveClass(/upload-saved/);
    await expect(treeRow(page, `${d}/existing.md`)).not.toHaveClass(/upload-saved/);
    // No window is opened.
    await expect(page.locator(".preview-window")).toHaveCount(0);
    // The highlight and the toast go away after a few seconds.
    await expect(treeRow(page, `${d}/a.txt`)).not.toHaveClass(/upload-saved/, { timeout: 8000 });
    await expect(page.locator(".upload-toast")).toHaveCount(0, { timeout: 8000 });
  });

  test("file names are normalized to NFC before checking and sending", async ({ page }) => {
    // "ガ" decomposed (as macOS Finder may give it) and composed.
    const nfd = "\u30AB\u3099.txt";
    const nfc = "\u30AC.txt";
    const d = makeCaseDir("nfc", { [nfc]: "old" });
    await page.goto("/");
    const row = treeRow(page, d);
    await row.waitFor();
    await drop(row, await dataTransfer(page, [{ name: nfd, content: "new" }]));
    // The composed name already exists, so the dialog asks.
    await expect(modal(page)).toBeVisible();
    await expect(fileRow(page, nfc).locator(".upload-conflict-select")).toHaveValue("rename");
    await page.locator(".upload-start-btn").click();
    await expect(modal(page)).toBeHidden();
    expect(readIfExists(served(d, "\u30AC (1).txt"))).toBe("new");
    expect(fs.existsSync(served(d, nfd))).toBe(false);
  });

  test("drop on a file row uploads into the file's directory", async ({ page }) => {
    const d = makeCaseDir("file-drop", { "raw/run-01.log": "log" });
    await page.goto("/");
    await treeRow(page, d).click();
    await treeRow(page, `${d}/raw`).click();
    const fileRowLoc = treeRow(page, `${d}/raw/run-01.log`);
    await fileRowLoc.waitFor();

    const dt = await dataTransfer(page, [{ name: "run-02.log", content: "second" }]);
    await dragOver(fileRowLoc, dt);
    await expect(treeLi(page, `${d}/raw`)).toHaveClass(/upload-drop-target/);
    await expect(fileRowLoc).toHaveClass(/upload-drop-source/);
    await expect(page.locator("#upload-drop-label")).toHaveText(`Upload to /${d}/raw/`);
    await fileRowLoc.dispatchEvent("drop", { dataTransfer: dt });

    await expect.poll(() => readIfExists(served(d, "raw", "run-02.log"))).toBe("second");
    expect(fs.existsSync(served(d, "run-02.log"))).toBe(false);
    await expect(treeRow(page, `${d}/raw/run-02.log`)).toHaveClass(/upload-saved/);
  });

  test("drop on the blank part of the tree uploads to the top", async ({ page }) => {
    const name = `top-${crypto.randomBytes(3).toString("hex")}.txt`;
    await page.goto("/");
    await page.locator("#file-tree .dir-entry").first().waitFor();
    const sidebar = page.locator("#sidebar");

    const dt = await dataTransfer(page, [{ name, content: "top" }]);
    await dragOver(sidebar, dt);
    await expect(sidebar).toHaveClass(/upload-drop-top/);
    await expect(page.locator("#upload-drop-label")).toHaveText("Upload to / (top)");
    await sidebar.dispatchEvent("drop", { dataTransfer: dt });

    await expect.poll(() => readIfExists(served(name))).toBe("top");
    await expect(treeRow(page, name)).toHaveClass(/upload-saved/);
    await expect(sidebar).not.toHaveClass(/upload-drop-top/);
  });

  test("dragging over a collapsed directory expands it after a pause", async ({ page }) => {
    const d = makeCaseDir("spring", { "deep/inner.txt": "inner" });
    await page.goto("/");
    await treeRow(page, d).click();
    const deep = treeRow(page, `${d}/deep`);
    await deep.waitFor();
    await expect(treeLi(page, `${d}/deep`)).not.toHaveAttribute("data-opened", "true");

    const dt = await dataTransfer(page, [{ name: "x.txt", content: "x" }]);
    await dragOver(deep, dt);
    await expect(treeRow(page, `${d}/deep/inner.txt`)).toBeVisible({ timeout: 3000 });
    await expect(treeLi(page, `${d}/deep`)).toHaveAttribute("data-opened", "true");

    // Dropping on the row inside uploads there; the directory stays open.
    const inner = treeRow(page, `${d}/deep/inner.txt`);
    await drop(inner, dt);
    await expect.poll(() => readIfExists(served(d, "deep", "x.txt"))).toBe("x");
    await expect(treeLi(page, `${d}/deep`)).toHaveAttribute("data-opened", "true");
  });

  test("moving to another row before the pause does not expand", async ({ page }) => {
    const d = makeCaseDir("spring-cancel", { "one/a.txt": "a", "two/b.txt": "b" });
    await page.goto("/");
    await treeRow(page, d).click();
    await treeRow(page, `${d}/one`).waitFor();
    const dt = await dataTransfer(page, [{ name: "x.txt", content: "x" }]);
    await dragOver(treeRow(page, `${d}/one`), dt);
    await page.waitForTimeout(300);
    await dragOver(treeRow(page, `${d}/two`), dt);
    await page.waitForTimeout(1200);
    await expect(treeLi(page, `${d}/one`)).not.toHaveAttribute("data-opened", "true");
    await expect(treeLi(page, `${d}/two`)).toHaveAttribute("data-opened", "true");
  });

  test("drop on the window area opens the dialog with the files listed", async ({ page }) => {
    const d = makeCaseDir("main-drop");
    await page.goto("/");
    await page.locator("#file-tree .dir-entry").first().waitFor();

    const dt = await dataTransfer(page, [
      { name: "one.txt", content: "1" },
      { name: "two.txt", content: "22" },
    ]);
    await page.locator("#main").dispatchEvent("dragenter", { dataTransfer: dt });
    const overlay = page.locator("#upload-drop-overlay");
    await expect(overlay).toBeVisible();
    await expect(overlay).toContainText("Drop files here to open the upload dialog");
    await drop(overlay, dt);

    await expect(modal(page)).toBeVisible();
    await expect(overlay).toBeHidden();
    await expect(fileRows(page)).toHaveCount(2);
    await expect(fileRow(page, "one.txt")).toBeVisible();
    await expect(fileRow(page, "two.txt")).toBeVisible();
    // First upload in this browser: the destination is the top.
    await expect(page.locator(".upload-dest-path")).toHaveText("/ (top)");
    await expect(page.locator(".upload-dest-path")).not.toHaveClass(/not-top/);

    // Choose the destination in the dialog's tree.
    await page.locator(`.upload-dest-row[data-path="${d}"]`).click();
    await expect(page.locator(".upload-dest-path")).toHaveText(`/${d}/`);
    await expect(page.locator(".upload-dest-path")).toHaveClass(/not-top/);
    await expect(page.locator(`.upload-dest-row[data-path="${d}"]`)).toHaveClass(/selected/);

    const start = page.locator(".upload-start-btn");
    await expect(start).toHaveText("Upload (2)");
    await start.click();
    await expect(modal(page)).toBeHidden();
    await expect(page.locator(".toast")).toContainText(`Uploaded 2 files to /${d}/`);
    expect(readIfExists(served(d, "one.txt"))).toBe("1");
    expect(readIfExists(served(d, "two.txt"))).toBe("22");
    await expect(treeRow(page, `${d}/one.txt`)).toHaveClass(/upload-saved/);
  });

  test("files dropped on the open dialog are added to its list", async ({ page }) => {
    const d = makeCaseDir("dialog-add");
    await page.goto("/");
    await treeRow(page, d).waitFor();
    await page.locator("#upload-btn").click();
    await expect(modal(page)).toBeVisible();
    await expect(page.locator(".upload-file-empty")).toBeVisible();
    await expect(page.locator(".upload-start-btn")).toBeDisabled();

    const dialog = page.locator(".upload-dialog");
    await dialog.dispatchEvent("dragenter", {
      dataTransfer: await dataTransfer(page, [{ name: "a.txt", content: "a" }]),
    });
    await expect(page.locator(".upload-modal-drop-hint")).toBeVisible();
    await expect(page.locator(".upload-modal-drop-hint")).toHaveText("Drop to add the files to the list");
    await page
      .locator(".upload-modal-drop-hint")
      .dispatchEvent("drop", { dataTransfer: await dataTransfer(page, [{ name: "a.txt", content: "a" }]) });
    await expect(page.locator(".upload-modal-drop-hint")).toBeHidden();
    await expect(fileRows(page)).toHaveCount(1);

    // A drop anywhere while the dialog is open adds to the list, and the
    // destination does not change.
    await drop(
      treeRow(page, d),
      await dataTransfer(page, [
        { name: "a.txt", content: "a2" },
        { name: "b.txt", content: "b" },
      ]),
    );
    await expect(fileRows(page)).toHaveCount(2);
    await expect(page.locator(".upload-dialog-notice")).toHaveText("Replaced a.txt in the list.");
    await expect(page.locator(".upload-dest-path")).toHaveText("/ (top)");

    // Remove a file from the list.
    await fileRow(page, "b.txt").locator(".upload-file-remove").click();
    await expect(fileRows(page)).toHaveCount(1);

    // Upload into the case directory: the replacing file is sent.
    await page.locator(`.upload-dest-row[data-path="${d}"]`).click();
    await page.locator(".upload-start-btn").click();
    await expect(modal(page)).toBeHidden();
    expect(readIfExists(served(d, "a.txt"))).toBe("a2");
    expect(fs.existsSync(served(d, "b.txt"))).toBe(false);
  });

  test("cancel closes the dialog without uploading", async ({ page }) => {
    const name = `cancel-${crypto.randomBytes(3).toString("hex")}.txt`;
    await page.goto("/");
    await page.locator("#file-tree .dir-entry").first().waitFor();
    await page.locator("#upload-btn").click();
    await page.setInputFiles(".upload-file-input", {
      name,
      mimeType: "text/plain",
      buffer: Buffer.from("c"),
    });
    await expect(fileRows(page)).toHaveCount(1);
    await page.locator(".upload-cancel-btn").click();
    await expect(modal(page)).toBeHidden();
    await page.waitForTimeout(300);
    expect(fs.existsSync(served(name))).toBe(false);
  });

  test("a tree drop with existing names opens the dialog to choose rename, overwrite or skip", async ({ page }) => {
    const d = makeCaseDir("conflict", {
      "a.txt": "old-a",
      "b.txt": "old-b",
      "c.txt": "old-c",
      "sub/": "",
    });
    await page.goto("/");
    const row = treeRow(page, d);
    await row.waitFor();
    await drop(
      row,
      await dataTransfer(page, [
        { name: "a.txt", content: "new-a" },
        { name: "b.txt", content: "new-b" },
        { name: "c.txt", content: "new-c" },
        { name: "sub", content: "new-sub" },
        { name: "new.txt", content: "new" },
      ]),
    );

    // The dialog opens with the drop's destination, holding every file.
    await expect(modal(page)).toBeVisible();
    await expect(fileRows(page)).toHaveCount(5);
    await expect(page.locator(".upload-dialog-reason")).toContainText(`/${d}/`);
    await expect(page.locator(".upload-dest-path")).toHaveText(`/${d}/`);
    await expect(page.locator(".upload-dest-path")).toHaveClass(/not-top/);
    await expect(page.locator(`.upload-dest-row[data-path="${d}"]`)).toHaveClass(/selected/);

    // Rename is the default; a same-name directory offers only rename and skip.
    const select = (name: string) => fileRow(page, name).locator(".upload-conflict-select");
    await expect(select("a.txt")).toHaveValue("rename");
    await expect(select("sub").locator("option")).toHaveText(["Rename", "Skip"]);
    await expect(select("a.txt").locator("option")).toHaveText(["Rename", "Overwrite", "Skip"]);
    await expect(select("new.txt")).toHaveCount(0);

    // The bulk choice is shown for two or more conflicts.
    const bulk = page.locator(".upload-bulk");
    await expect(bulk).toBeVisible();
    await expect(bulk).toContainText("4 files have names that exist");
    await page.locator(".upload-bulk-select").selectOption("overwrite");
    await expect(select("a.txt")).toHaveValue("overwrite");
    await expect(select("b.txt")).toHaveValue("overwrite");
    await expect(select("c.txt")).toHaveValue("overwrite");
    await expect(select("sub")).toHaveValue("rename");

    await select("b.txt").selectOption("rename");
    await select("c.txt").selectOption("skip");
    await expect(page.locator(".upload-start-btn")).toHaveText("Upload (4)");
    await page.locator(".upload-start-btn").click();

    await expect(modal(page)).toBeHidden();
    expect(readIfExists(served(d, "a.txt"))).toBe("new-a");
    expect(readIfExists(served(d, "b.txt"))).toBe("old-b");
    expect(readIfExists(served(d, "b (1).txt"))).toBe("new-b");
    expect(readIfExists(served(d, "c.txt"))).toBe("old-c");
    expect(readIfExists(served(d, "sub (1)"))).toBe("new-sub");
    expect(readIfExists(served(d, "new.txt"))).toBe("new");
    await expect(treeRow(page, `${d}/b (1).txt`)).toHaveClass(/upload-saved/);
  });

  test("header button and file chooser upload, and the next dialog starts at the last destination", async ({ page }) => {
    const d = makeCaseDir("chooser", { "nested/": "" });
    await page.goto("/");
    await treeRow(page, d).waitFor();

    await page.locator("#upload-btn").click();
    await expect(modal(page)).toBeVisible();
    const chooser = page.waitForEvent("filechooser");
    await page.locator(".upload-choose-btn").click();
    await (await chooser).setFiles([
      { name: "picked.txt", mimeType: "text/plain", buffer: Buffer.from("picked") },
      { name: "other.txt", mimeType: "text/plain", buffer: Buffer.from("other") },
    ]);
    await expect(fileRows(page)).toHaveCount(2);

    // Expand the case directory in the dialog's tree and choose its child.
    await page.locator(`.upload-dest-row[data-path="${d}"]`).click();
    await page.locator(`.upload-dest-row[data-path="${d}/nested"]`).click();
    await expect(page.locator(".upload-dest-path")).toHaveText(`/${d}/nested/`);
    await page.locator(".upload-start-btn").click();
    await expect(modal(page)).toBeHidden();
    expect(readIfExists(served(d, "nested", "picked.txt"))).toBe("picked");

    // The next dialog starts at the last destination, highlighted.
    await page.locator("#upload-btn").click();
    await expect(page.locator(".upload-dest-path")).toHaveText(`/${d}/nested/`);
    await expect(page.locator(".upload-dest-path")).toHaveClass(/not-top/);
    await expect(page.locator(`.upload-dest-row[data-path="${d}/nested"]`)).toHaveClass(/selected/);
    await page.keyboard.press("Escape");
    await expect(modal(page)).toBeHidden();

    // A destination that no longer exists falls back to the top.
    fs.rmSync(served(d, "nested"), { recursive: true });
    await page.locator("#upload-btn").click();
    await expect(page.locator(".upload-dest-path")).toHaveText("/ (top)");
    await expect(page.locator(".upload-dest-path")).not.toHaveClass(/not-top/);
  });

  test("a file over the size limit is not sent", async ({ page }) => {
    const d = makeCaseDir("too-big");
    await page.goto("/");
    const row = treeRow(page, d);
    await row.waitFor();
    await drop(
      row,
      await dataTransfer(page, [
        { name: "big.bin", size: maxUploadBytes + 1 },
        { name: "small.txt", content: "small" },
      ]),
    );
    const toast = page.locator(".upload-toast");
    await expect(toast).toHaveClass(/error/);
    await expect(toast).toContainText("1 of 2 failed");
    await expect(toast.locator(".upload-toast-item.status-failed")).toContainText(
      "Exceeds the upload size limit (1 MB)",
    );
    await expect.poll(() => readIfExists(served(d, "small.txt"))).toBe("small");
    expect(fs.existsSync(served(d, "big.bin"))).toBe(false);

    // A toast with a failure stays until it is closed.
    await page.waitForTimeout(4000);
    await expect(toast).toBeVisible();
    await toast.locator(".upload-toast-close").click();
    await expect(toast).toHaveCount(0);

    // In the dialog the file is marked and not counted.
    await page.locator("#upload-btn").click();
    await page.setInputFiles(".upload-file-input", [
      { name: "big.bin", mimeType: "application/octet-stream", buffer: Buffer.alloc(maxUploadBytes + 1) },
    ]);
    await expect(fileRow(page, "big.bin").locator(".upload-file-note")).toHaveText(
      "Exceeds the upload size limit (1 MB)",
    );
    await expect(page.locator(".upload-start-btn")).toBeDisabled();
  });

  test("dropped folders are left out and named in a message", async ({ page }) => {
    const d = makeCaseDir("folders");
    await page.goto("/");
    const row = treeRow(page, d);
    await row.waitFor();
    // A File in a synthetic DataTransfer has no entry; make "photos" a folder.
    await page.evaluate(() => {
      const orig = DataTransferItem.prototype.webkitGetAsEntry;
      DataTransferItem.prototype.webkitGetAsEntry = function () {
        const f = this.getAsFile();
        if (f && f.name === "photos") {
          return { isDirectory: true, isFile: false, name: "photos" } as unknown as FileSystemEntry;
        }
        return orig.call(this);
      };
    });
    await drop(
      row,
      await dataTransfer(page, [
        { name: "photos", content: "" },
        { name: "keep.txt", content: "keep" },
      ]),
    );
    await expect(page.locator(".toast.toast-warning")).toHaveText("Folders cannot be uploaded (photos)");
    await expect.poll(() => readIfExists(served(d, "keep.txt"))).toBe("keep");
    expect(fs.existsSync(served(d, "photos"))).toBe(false);
  });

  test("a 409 for a tree drop is reported in the toast", async ({ page }) => {
    const d = makeCaseDir("race", { "report.pdf": "first" });
    await page.goto("/");
    const row = treeRow(page, d);
    await row.waitFor();
    // Hide the existing file from the browser's check, as when another drop
    // of the same name is still waiting in the queue.
    await page.route(`**/api/lsdir/${d}`, (route) =>
      route.fulfill({ status: 200, contentType: "application/json", body: "[]" }),
    );
    await drop(row, await dataTransfer(page, [{ name: "report.pdf", content: "second" }]));
    const toast = page.locator(".upload-toast");
    await expect(toast).toHaveClass(/error/);
    await expect(toast).toContainText("A file with the same name already exists (409)");
    await expect(modal(page)).toBeHidden();
    expect(readIfExists(served(d, "report.pdf"))).toBe("first");
  });

  test("abort in the dialog stops the remaining files", async ({ page }) => {
    const d = makeCaseDir("abort");
    await page.goto("/");
    await treeRow(page, d).waitFor();
    // Hold the uploads so that the dialog stays busy.
    await page.route("**/api/upload/**", async (route) => {
      await new Promise((r) => setTimeout(r, 3000));
      await route.continue().catch(() => {});
    });
    await page.locator("#upload-btn").click();
    await page.setInputFiles(".upload-file-input", [
      { name: "f1.txt", mimeType: "text/plain", buffer: Buffer.from("1") },
      { name: "f2.txt", mimeType: "text/plain", buffer: Buffer.from("2") },
      { name: "f3.txt", mimeType: "text/plain", buffer: Buffer.from("3") },
    ]);
    await page.locator(`.upload-dest-row[data-path="${d}"]`).click();
    await page.locator(".upload-start-btn").click();
    const cancel = page.locator(".upload-cancel-btn");
    await expect(cancel).toHaveText("Abort");
    // Files cannot be added while uploading.
    await drop(page.locator(".upload-dialog"), await dataTransfer(page, [{ name: "late.txt", content: "l" }]));
    await expect(page.locator(".upload-dialog-notice")).toHaveText(
      "Files cannot be added after the upload has started.",
    );
    await expect(fileRows(page)).toHaveCount(3);

    await cancel.click();
    await expect(cancel).toHaveText("Close");
    await expect(fileRow(page, "f1.txt").locator(".upload-file-note")).toHaveText(
      /^(Aborted|Result unknown \(check the destination folder\))$/,
    );
    await expect(fileRow(page, "f2.txt").locator(".upload-file-note")).toHaveText("Aborted");
    await expect(fileRow(page, "f3.txt").locator(".upload-file-note")).toHaveText("Aborted");
    await cancel.click();
    await expect(modal(page)).toBeHidden();
    await page.waitForTimeout(500);
    expect(fs.existsSync(served(d, "f2.txt"))).toBe(false);
    expect(fs.existsSync(served(d, "f3.txt"))).toBe(false);
  });

  test("abort in the progress toast stops the files of the tree drop", async ({ page }) => {
    const d = makeCaseDir("toast-abort");
    await page.goto("/");
    const row = treeRow(page, d);
    await row.waitFor();
    await page.route("**/api/upload/**", async (route) => {
      await new Promise((r) => setTimeout(r, 3000));
      await route.continue().catch(() => {});
    });
    await drop(
      row,
      await dataTransfer(page, [
        { name: "t1.txt", content: "1" },
        { name: "t2.txt", content: "2" },
      ]),
    );
    const toast = page.locator(".upload-toast");
    await expect(toast.locator(".upload-toast-title")).toHaveText("Uploading 1 of 2\u2026");
    await toast.locator(".upload-toast-abort").click();
    await expect(toast).toHaveClass(/error/);
    await expect(toast.locator(".upload-toast-item", { hasText: "t2.txt" })).toContainText("Aborted");
    await expect(toast.locator(".upload-toast-abort")).toBeHidden();
    await page.waitForTimeout(500);
    expect(fs.existsSync(served(d, "t2.txt"))).toBe(false);
  });

  test("a 409 in the dialog returns the file for a new choice", async ({ page }) => {
    const d = makeCaseDir("dialog-409", { "data.csv": "old" });
    await page.goto("/");
    await treeRow(page, d).waitFor();
    // Hide data.csv from the browser's checks, as if it appeared during the upload.
    const hide = (route: import("@playwright/test").Route) =>
      route.fulfill({ status: 200, contentType: "application/json", body: "[]" });
    await page.route(`**/api/lsdir/${d}`, hide);
    await page.locator("#upload-btn").click();
    await page.setInputFiles(".upload-file-input", [
      { name: "data.csv", mimeType: "text/csv", buffer: Buffer.from("new") },
      { name: "other.csv", mimeType: "text/csv", buffer: Buffer.from("other") },
    ]);
    await page.locator(`.upload-dest-row[data-path="${d}"]`).click();
    await expect(page.locator(".upload-start-btn")).toHaveText("Upload (2)");
    await page.locator(".upload-start-btn").click();

    // The dialog stays open with the result of each file.
    await expect(page.locator(".upload-cancel-btn")).toHaveText("Close");
    await expect(fileRow(page, "data.csv").locator(".upload-file-note")).toContainText(
      "A file with the same name already exists (409)",
    );
    await expect(fileRow(page, "other.csv").locator(".upload-file-note")).toHaveText("Uploaded");
    const again = page.locator(".upload-again-btn");
    await expect(again).toHaveText("Choose again (1)");

    await page.unroute(`**/api/lsdir/${d}`, hide);
    await again.click();
    await expect(fileRows(page)).toHaveCount(1);
    const select = fileRow(page, "data.csv").locator(".upload-conflict-select");
    await expect(select).toHaveValue("rename");
    await select.selectOption("overwrite");
    await page.locator(".upload-start-btn").click();
    await expect(modal(page)).toBeHidden();
    expect(readIfExists(served(d, "data.csv"))).toBe("new");
    expect(readIfExists(served(d, "other.csv"))).toBe("other");
  });

  test("a drop inside a text preview opens the dialog instead of the file", async ({ page }) => {
    const d = makeCaseDir("iframe", { "note.txt": "note" });
    await page.goto("/");
    await treeRow(page, d).click();
    await treeRow(page, `${d}/note.txt`).locator(".name").click();
    const iframe = page.locator(".preview-window iframe");
    await expect(iframe).toBeVisible();
    // The guard is attached in the iframe's onload, with the font.
    const frame = await (await iframe.elementHandle())!.contentFrame();
    await frame!.waitForSelector("#catscope-font-style", { state: "attached" });
    await expect
      .poll(() => frame!.evaluate(() => document.documentElement.getAttribute("data-catscope-drop-guard")))
      .toBe("true");

    const dt = await dataTransfer(frame!, [{ name: "from-iframe.txt", content: "i" }]);
    await frame!.locator("body").dispatchEvent("dragenter", { dataTransfer: dt });
    await expect(page.locator("#upload-drop-overlay")).toBeVisible();
    await frame!.locator("body").dispatchEvent("drop", { dataTransfer: dt });
    await expect(modal(page)).toBeVisible();
    await expect(fileRow(page, "from-iframe.txt")).toBeVisible();
  });
});

test.describe("File upload disabled", () => {
  // The default e2e server runs with --no-password, so upload is disabled.
  test("there is no Upload button, overlay or dialog", async ({ page }) => {
    await page.goto("/");
    await expect(page.locator("body")).toHaveAttribute("data-upload-enabled", "false");
    await expect(page.locator("#upload-btn")).toHaveCount(0);
    await expect(page.locator("#upload-drop-overlay")).toHaveCount(0);
    await expect(page.locator("#upload-modal")).toHaveCount(0);
  });

  test("a dropped file shows a toast and is not uploaded", async ({ page }) => {
    const name = `disabled-${crypto.randomBytes(3).toString("hex")}.txt`;
    await page.goto("/");
    const row = page.locator('#file-tree .dir-entry[data-type="dir"]').first();
    await row.waitFor();
    const dt = await dataTransfer(page, [{ name, content: "x" }]);
    await dragOver(row, dt);
    await expect(page.locator("#file-tree .upload-drop-target")).toHaveCount(0);
    await row.dispatchEvent("drop", { dataTransfer: dt });
    await expect(page.locator(".toast")).toHaveText(
      "Upload is disabled (it can be enabled when catscope starts)",
    );
    await expect(page).toHaveURL(/\/$/);

    // The same in the window area.
    await drop(page.locator("#main"), dt);
    await expect(page.locator(".toast")).toHaveCount(2);

    const testdata = path.join(__dirname, "..", "testdata");
    expect(fs.existsSync(path.join(testdata, name))).toBe(false);

    // The server refuses uploads as well.
    const res = await page.request.post(`/api/upload/?name=${name}`, {
      headers: { "Content-Type": "application/octet-stream" },
      data: "x",
    });
    expect(res.status()).toBe(403);
    expect((await res.json()).error).toBe("upload_disabled");
    expect(fs.existsSync(path.join(testdata, name))).toBe(false);
  });
});
