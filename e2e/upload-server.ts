// Settings of the catscope server with file upload enabled that the upload
// e2e tests run against (see scripts/start-upload-server.sh). It serves a
// temporary directory, so the tests never change e2e/testdata.
import * as os from "os";
import * as path from "path";

export const uploadPort = process.env.CATSCOPE_TEST_UPLOAD_PORT || "4568";
export const uploadBaseURL = `http://127.0.0.1:${uploadPort}`;
export const uploadDir = path.join(os.tmpdir(), `catscope-e2e-upload-${uploadPort}`);
export const uploadPassword = "catscope-e2e-password";
// Small, so that a test can make a file over the limit.
export const maxUploadSize = "1MB";
export const maxUploadBytes = 1024 * 1024;
