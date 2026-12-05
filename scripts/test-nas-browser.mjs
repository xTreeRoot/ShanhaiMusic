/** Headless browser regression against an installed real package in the NAS slot.
 * Auth service may be a fixture; results explicitly identify that boundary.
 * No production token or scoped launch URL is printed in evidence.
 */
import fs from "node:fs/promises";
import path from "node:path";
import { createRequire } from "node:module";
import assert from "node:assert/strict";
const require = createRequire(import.meta.url);
const { chromium } = require("playwright");
const root = path.resolve(process.env.NAS_EVIDENCE || "work/nas-integration");
const host = process.env.NAS_HOST || "http://127.0.0.1:18789";
const credentials = process.env.NAS_AUTH_TOKEN_FILE
  ? {admin:(await fs.readFile(process.env.NAS_AUTH_TOKEN_FILE,'utf8')).trim()}
  : JSON.parse(await fs.readFile(process.env.NAS_FIXTURE_CREDENTIALS || 'MISSING_NAS_FIXTURE_CREDENTIALS','utf8'));

const mediaFile =
  process.env.NAS_TEST_MEDIA ||
  path.join(root, "fixtures/Original-CC0-Test.wav");
const sanitize = (text) =>
  String(text).replace(/_session\/[A-Za-z0-9_-]+/g, "_session/[REDACTED]");
const sessions = {};
for (const user of Object.keys(credentials).filter(name=>["admin","bob"].includes(name))) {
  const response = await fetch(`${host}/nas-apps/v1/apps/shanhai/session`, {
    method: "POST",
    headers: { Authorization: credentials[user] },
  });
  assert.equal(response.status, 200);
  sessions[user] = new URL((await response.json()).url, host).href;
}
let launch = sessions.admin;
const harnessHTML = () => {
  return `<!doctype html><html><head><title>山海 NAS 隔离验收</title></head><body style="margin:0;background:#101515"><iframe title="山海应用" sandbox="allow-scripts allow-forms allow-downloads" allow="autoplay; fullscreen; picture-in-picture" src="${launch}" style="width:100vw;height:100vh;border:0"></iframe></body></html>`;
};
const browser = await chromium.launch({
  headless: true,
  ...(process.env.NAS_CHROMIUM ? {executablePath:process.env.NAS_CHROMIUM} : {}),
});
const installedResponse=await fetch(`${host}/nas-apps/v1/apps`,{headers:{Authorization:credentials.admin}});
assert.equal(installedResponse.status,200);
const installed=(await installedResponse.json()).find(item=>item.id==='shanhai');
const report = {
  host,
  package:installed,
  auth: process.env.NAS_AUTH_TOKEN_FILE ? "real isolated OpenList authentication; real installed Shanhai package" : "isolated fake OpenList authentication; real Shanhai native package and Web UI",
  checks: [],
  console: [],
  pageErrors: [],
};
const context = await browser.newContext({
  viewport: { width: 1380, height: 900 },
});
const page = await context.newPage();
page.on("console", (message) => {
  if (["error","warning"].includes(message.type())) report.console.push(sanitize(message.text()));
});
page.on("pageerror", (error) =>
  report.pageErrors.push(sanitize(error.message)),
);
const check = (name, value) => {
  assert.ok(value, name);
  report.checks.push({ name, result: value });
};
try {
  await page.route(`${host}/__shanhai_browser_test__/`, (route) =>
    route.fulfill({
      status: 200,
      contentType: "text/html",
      body: harnessHTML(),
    }),
  );
  await page.goto(`${host}/__shanhai_browser_test__/`);
  const iframe = page.frameLocator("iframe");
  await iframe
    .locator("#connection")
    .filter({ hasText: /^0\./ })
    .waitFor({ timeout: 20000 });
  let frame = page.frames().find((item) => item !== page.mainFrame());
  const isolation = await frame.evaluate(() => {
    const result = { origin: location.origin };
    try {
      parent.sessionStorage.getItem("token");
      result.parentStorageAccessible = true;
    } catch {
      result.parentStorageAccessible = false;
    }
    try {
      parent.document.body;
      result.parentDOMAccessible = true;
    } catch {
      result.parentDOMAccessible = false;
    }
    return result;
  });
  check(
    "opaque frame cannot read parent NAS DOM/storage",
    !isolation.parentStorageAccessible && !isolation.parentDOMAccessible,
  );
  await iframe.getByRole("button", { name: "资料库", exact: true }).click();
  const runName = `Original-CC0-${Date.now()}`;
  await iframe
    .locator("#media-file")
    .setInputFiles({
      name: `${runName}.wav`,
      mimeType: "audio/wav",
      buffer: await fs.readFile(mediaFile),
    });
  await iframe.getByRole("status").filter({ hasText: "已导入" }).waitFor();
  // Wait for the actual asynchronous desktop local index, not a mocked row.
  let found;
  for (let i = 0; i < 50; i++) {
    const response = await fetch(new URL("api/source", sessions.admin), {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "X-Shanhai-Request": "1",
        Origin: "null",
      },
      body: JSON.stringify({
        source: "local",
        method: "search",
        query: runName,
        kind: "tracks",
        offset: 0,
      }),
    });
    assert.equal(response.status, 200);
    found = await response.json();
    if (found.tracks?.length) break;
    await new Promise((resolve) => setTimeout(resolve, 100));
  }
  check(
    "real upload indexed by desktop local.Source",
    found.tracks?.length > 0,
  );
  await iframe.locator("#query").fill(runName);
  await iframe
    .locator("#search-form")
    .getByRole("button", { name: "搜索", exact: true })
    .click();
  await iframe
    .getByRole("button", { name: /^播放 .*Original-CC0/ })
    .first()
    .click();
  await frame.waitForFunction(
    () => {
      const audio = document.querySelector("#audio");
      return audio && !audio.paused && audio.currentTime > 0.3;
    },
    { timeout: 15000 },
  );
  const before = await frame.evaluate(() => ({
    time: document.querySelector("#audio").currentTime,
    duration: document.querySelector("#audio").duration,
    readyState: document.querySelector("#audio").readyState,
  }));
  check(
    "native browser decoded and played real authored WAV",
    before.time > 0.3 && before.duration > 20 && before.readyState >= 2,
  );
  await iframe.locator("#seek").evaluate((node) => {
    node.value = "600";
    node.dispatchEvent(new Event("change", { bubbles: true }));
  });
  await frame.waitForFunction(
    () => document.querySelector("#audio").currentTime > 12,
  );
  const after = await frame.evaluate(
    () => document.querySelector("#audio").currentTime,
  );
  check("seek control changed actual media position", after > 12);
  const mediaURL = await frame.evaluate(
    () => document.querySelector("#audio").src,
  );
  const range = await fetch(mediaURL, {
    headers: { Range: "bytes=4096-8191", Origin: "null" },
  });
  const bytes = new Uint8Array(await range.arrayBuffer());
  const original = new Uint8Array(await fs.readFile(mediaFile));
  check(
    "same host media grant returns correct Range bytes",
    range.status === 206 &&
      Buffer.from(bytes).equals(Buffer.from(original.subarray(4096, 8192))),
  );
  report.media = {
    duration: before.duration,
    before: before.time,
    after,
    rangeStatus: range.status,
    contentRange: range.headers.get("content-range"),
    mime: range.headers.get("content-type"),
  };
  await iframe.locator("#play-pause").click();
  await iframe
    .getByRole("button", { name: /^资料库收藏 .*Original-CC0/ })
    .first()
    .click();
  await iframe.getByRole("button", { name: "资料库", exact: true }).click();
  await iframe
    .getByRole("button", { name: "新建融合歌单", exact: true })
    .click();
  await iframe
    .getByRole("dialog")
    .getByRole("textbox")
    .fill(`浏览器融合验收 ${Date.now()}`);
  await iframe
    .getByRole("dialog")
    .getByRole("button", { name: "确定", exact: true })
    .click();
  await iframe
    .getByRole("heading", { name: "融合歌单", exact: true })
    .waitFor();
  await iframe.getByRole("button", { name: "设置", exact: true }).click();
  await iframe.getByLabel("音频音质", { exact: true }).selectOption("lossless");
  await iframe.getByRole("status").filter({ hasText: "设置已保存" }).waitFor();
  const snapshotResponse = await fetch(new URL("api/state", sessions.admin), {
    headers: { Origin: "null" },
  });
  const snapshot = await snapshotResponse.json();
  check(
    "favorites/fusion/quality/queue persisted through actual Web operations",
    snapshot.favorites.length > 0 &&
      snapshot.fusion.playlists.length > 0 &&
      snapshot.settings.quality === "lossless" &&
      snapshot.queue.length > 0,
  );
  await page.reload();
  frame = page.frames().find((item) => item !== page.mainFrame());
  await page
    .frameLocator("iframe")
    .locator("#connection")
    .filter({ hasText: /^0\./ })
    .waitFor();
  await frame.waitForFunction(
    () => document.querySelector("#audio").readyState >= 1,
  );
  const restored = await frame.evaluate(() => ({
    paused: document.querySelector("#audio").paused,
    time: document.querySelector("#audio").currentTime,
  }));
  check(
    "reload restored paused queue and seek position",
    restored.paused && restored.time > 10,
  );
  await page.screenshot({
    path: path.join(root, "web-desktop.png"),
    fullPage: true,
  });
  if(sessions.bob) {
  const bob = await fetch(new URL("api/bootstrap", sessions.bob), {
    headers: { Origin: "null" },
  });
  const bobState = await bob.json();
  check(
    "second user has no first-user library or state",
    bobState.localCount === 0 &&
      bobState.state.favorites.length === 0 &&
      bobState.state.fusion.playlists.length === 0,
  );
  const bobMedia = new URL(
    `media/${new URL(mediaURL).pathname.split("/").pop()}`,
    sessions.bob,
  );
  const leaked = await fetch(bobMedia, { headers: { Origin: "null" } });
  check("cross-user opaque media handle denied", leaked.status === 404);
  }
  await page.setViewportSize({ width: 390, height: 844 });
  await page.screenshot({
    path: path.join(root, "web-mobile.png"),
    fullPage: true,
  });
  const width = await frame.evaluate(() => ({
    scroll: document.documentElement.scrollWidth,
    client: document.documentElement.clientWidth,
  }));
  check(
    "mobile viewport has no horizontal document overflow",
    width.scroll <= width.client,
  );
  check("no unhandled application page errors", report.pageErrors.length === 0);
  report.status = "passed";
} catch (error) {
  report.status = "failed";
  report.error = sanitize(error.stack);
  await page
    .screenshot({ path: path.join(root, "web-failure.png"), fullPage: true })
    .catch(() => {});
  throw new Error(sanitize(error.message));
} finally {
  await fs.writeFile(
    path.join(root, `browser-${new URL(host).port}.json`),
    JSON.stringify(report, null, 2) + "\n",
  );
  await context.close();
  await browser.close();
  console.log(JSON.stringify(report, null, 2));
}
