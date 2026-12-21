// Settings of the catscope server with file upload enabled that the upload
// e2e tests run against (see scripts/start-upload-server.sh). It serves a
// temporary directory, so the tests never change e2e/testdata.
import * as os from "os";
import * as path from "path";

export const uploadPort = process.env.CATSCOPE_TEST_UPLOAD_PORT || "4568";
export const uploadBaseURL = `http://127.0.0.1:${uploadPort}`;
export const uploadDir = path.join(os.tmpdir(), `catscope-e2e-upload-${uploadPort}`);
// The password must meet catscope's password rules (doc/SPEC.md, Section
// 4.2): at least 8 printable ASCII characters including a letter, a digit and
// a symbol. With one that breaks them, catscope asks again,
// scripts/start-upload-server.sh hangs at that prompt, and Playwright only
// reports that this webServer did not start within its 60 s timeout; no e2e
// test runs, including login.spec.ts and upload.spec.ts, which use this
// server. No single quote either: playwright.config.ts passes the password
// in single quotes.
export const uploadPassword = "catscope-e2e-Passw0rd";
// Small, so that a test can make a file over the limit.
export const maxUploadSize = "1MB";
export const maxUploadBytes = 1024 * 1024;
