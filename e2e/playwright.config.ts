import { defineConfig } from "@playwright/test";
import {
  maxUploadSize,
  uploadBaseURL,
  uploadDir,
  uploadPassword,
  uploadPort,
} from "./upload-server";

const port = process.env.CATSCOPE_TEST_PORT || "4567";

export default defineConfig({
  testDir: "./tests",
  timeout: 30000,
  retries: 0,
  use: {
    baseURL: `http://127.0.0.1:${port}`,
    headless: true,
  },
  webServer: [
    {
      command: `cd .. && go build -o catscope . && cd e2e/testdata && ../../catscope --port ${port} --no-password`,
      url: `http://127.0.0.1:${port}`,
      reuseExistingServer: false,
      timeout: 15000,
    },
    {
      // Password authentication with upload enabled, on its own port and
      // directory. The password is typed into a pseudo-terminal.
      command: `bash scripts/start-upload-server.sh ${uploadPort} '${uploadDir}' '${uploadPassword}' ${maxUploadSize}`,
      url: `${uploadBaseURL}/login`,
      reuseExistingServer: false,
      timeout: 60000,
      gracefulShutdown: { signal: "SIGTERM", timeout: 5000 },
    },
  ],
});
