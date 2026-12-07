import assert from "node:assert/strict";
import {execFile, spawn} from "node:child_process";
import {once} from "node:events";
import {mkdtemp, readFile, rm} from "node:fs/promises";
import {createServer} from "node:net";
import {tmpdir} from "node:os";
import {join} from "node:path";
import {setTimeout as delay} from "node:timers/promises";
import {promisify} from "node:util";

const directory = await mkdtemp(join(tmpdir(), "relayclock-browser-"));
const run = promisify(execFile);

async function until(work, name) {
  for (let i = 0; i < 120; i++) {
    if (await work()) return;
    await delay(75);
  }
  throw new Error("Timed out: " + name);
}

async function getPort() {
  const listener = createServer();
  listener.listen(0, "127.0.0.1");
  await once(listener, "listening");
  const port = listener.address().port;
  await new Promise((resolve, reject) => listener.close(error => error ? reject(error) : resolve()));
  return port;
}

async function remote(browser) {
  let startup = "";
  browser.stderr.on("data", chunk => {startup += chunk;});
  await until(() => startup.includes("DevTools listening on"), "browser opened");
  const port = /127[.]0[.]0[.]1:(\d+)\/devtools/.exec(startup)[1];
  const tabs = await (await fetch("http://127.0.0.1:" + port + "/json/list")).json();
  const socket = new WebSocket(tabs.find(item => item.type === "page").webSocketDebuggerUrl);
  await once(socket, "open");
  let next = 0;
  const handlers = new Map();
  socket.addEventListener("message", event => {
    const reply = JSON.parse(event.data);
    handlers.get(reply.id)?.(reply);
  });
  function send(method, params = {}) {
    const id = ++next;
    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => {
        handlers.delete(id);
        reject(new Error("Browser request timed out: " + method));
      }, 8000);
      handlers.set(id, reply => {
        clearTimeout(timer);
        handlers.delete(id);
        if (reply.error) reject(new Error(reply.error.message));
        else resolve(reply.result);
      });
      socket.send(JSON.stringify({id, method, params}));
    });
  }
  return {
    send,
    close() {socket.close();},
    async evaluate(action, ...args) {
      const payload = "(" + action.toString() + ")(..." + JSON.stringify(args) + ")";
      const reply = await send("Runtime.evaluate", {
        expression: payload, awaitPromise: true, returnByValue: true,
      });
      if (reply.exceptionDetails) {
        throw new Error(reply.exceptionDetails.exception?.description ?? reply.exceptionDetails.text);
      }
      return reply.result.value;
    },
  };
}

async function release(child) {
  if (child && child.exitCode === null && child.signalCode === null) {
    const closed = once(child, "close");
    child.kill();
    await closed;
  }
}

let server;
let browser;
let page;
try {
  const binary = join(directory, process.platform === "win32" ? "relayclock.exe" : "relayclock");
  await run("go", ["build", "-o", binary, "./cmd/relayclock"]);
  const port = await getPort();
  const origin = "http://127.0.0.1:" + port;
  server = spawn(binary, ["-listen", "127.0.0.1:" + port, "-data", join(directory, "trials")], {
    stdio: "ignore",
  });
  await until(async () => (await fetch(origin).catch(() => null))?.ok, "RelayClock opened");
  browser = spawn(process.env.CHROMIUM_BIN ?? "chromium", [
    "--headless", "--disable-gpu", "--remote-debugging-port=0",
    "--remote-debugging-address=127.0.0.1", "--window-size=1280,960",
    "--user-data-dir=" + join(directory, "profile"), "about:blank",
  ], {stdio: ["ignore", "ignore", "pipe"]});
  page = await remote(browser);
  const text = await readFile(new URL("../examples/dock.json", import.meta.url), "utf8");
  await page.send("Page.navigate", {url: origin + "/workshop/"});
  await until(() => page.evaluate(() => Boolean(document.getElementById("open-form"))), "workshop document loaded");
  await page.evaluate(json => {
    const files = new DataTransfer();
    files.items.add(new File([json], "dock.json", {type: "application/json"}));
    const field = document.querySelector("#trial-file");
    field.files = files.files;
    document.querySelector("#import-form button").click();
  }, text);
  await until(() => page.evaluate(() => Boolean(document.querySelector("#timeline svg"))), "import and real timeline");
  assert.match(await page.evaluate(() => document.querySelector("#lanes").innerText), /L5.*ambiguous/s);
  const nativeCSV = await page.evaluate(async () => (await fetch(document.getElementById("splits-export").href)).text());
  assert.match(nativeCSV, /dock-practice,1,L4,1,exchange,bounded,38,122/);
  await page.evaluate(() => document.querySelector('[data-view="calibration"]').click());
  await until(() => page.evaluate(() => !document.getElementById("calibration").hidden), "calibration view");
  const calibration = await page.evaluate(() => document.getElementById("calibration-info").innerText);
  assert.match(calibration, /Center rate.*reference ms per native unit/s);
  const sheet = await page.evaluate(async () => (await fetch(document.getElementById("calibration-export").href)).text());
  assert.match(sheet, /dock-practice,1,cam,video,interpolated/);
  await page.evaluate(() => {
    document.querySelector('[data-view="observations"]').click();
    const status = document.querySelector('#observations-filter select[name="status"]');
    status.value = "uncalibrated";
    status.dispatchEvent(new Event("input", {bubbles: true}));
  });
  assert.match(await page.evaluate(() => document.getElementById("observation-table").innerText), /spare.*Missing marks/s);
  await page.evaluate(() => {
    document.querySelector('[data-view="findings"]').click();
    document.getElementById("finding-text").value = "Check relay timing equipment.";
    document.querySelector("#add-finding button").click();
  });
  await until(() => page.evaluate(() => document.getElementById("findings-list").innerText.includes("Check relay")), "record submitted and persisted");
  await page.send("Page.reload");
  await until(() => page.evaluate(() => document.getElementById("revision")?.innerText.includes("inspection v1")), "persisted finding after reload");
  await page.evaluate(() => {
    document.querySelector('[data-view="findings"]').click();
    document.querySelector("#findings-list summary").click();
    document.querySelector("#findings-list textarea").value = "Relay equipment checked.";
    document.querySelector("#findings-list button").click();
  });
  await until(() => page.evaluate(() => document.getElementById("findings-list").innerText.includes("Relay equipment checked.")), "resolution shown");
  assert.match(await page.evaluate(() => document.getElementById("revision").innerText), /trial r1 · inspection v2/);
  await page.evaluate(() => document.querySelector('[data-view="overview"]').click());
  await until(() => page.evaluate(() => !document.getElementById("overview").hidden), "overview view");
  await page.evaluate(() => {
    [...document.querySelectorAll("#touch-selections summary")]
      .find(item => item.textContent.includes("2 touch candidates")).click();
  });
  await page.evaluate(() => {
    const row = [...document.querySelectorAll("#touch-selections li")]
      .find(item => item.textContent.includes("l5-touch-b"));
    [...row.querySelectorAll("button")].find(item => item.textContent === "Use for splits").click();
  });
  await until(() => page.evaluate(() =>
    document.getElementById("touch-selections").innerText.includes("Manually selected l5-touch-b")), "touch selection saved");
  const selectedCSV = await page.evaluate(async () => (await fetch(document.getElementById("splits-export").href)).text());
  assert.match(selectedCSV, /dock-practice,1,L5,1,swim,bounded,29236,29244,observed,horn,selected,l5-touch-b/);
  await page.evaluate(() => {
    [...document.querySelectorAll("#touch-selections button")]
      .find(item => item.textContent === "Withdraw selection").click();
  });
  await until(() => page.evaluate(() => {
    const text = document.getElementById("touch-selections").innerText;
    return text.includes("Ambiguous") && !text.includes("Manually selected");
  }), "automatic pairing restored");
  console.log("RelayClock browser PASS: JSON import, mapped timeline, native and calibration CSV, source filter, recorded finding, reload, resolution, touch selection, and withdrawal.");
} finally {
  page?.close();
  await release(browser);
  await release(server);
  await rm(directory, {recursive: true, force: true, maxRetries: 10, retryDelay: 150});
}

