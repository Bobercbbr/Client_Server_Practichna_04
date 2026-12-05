const { execSync } = require("node:child_process");
const path = require("node:path");

const root = path.resolve(__dirname, "..");

function loadPlaywright() {
  try {
    return require("playwright");
  } catch {
    const globalRoot = execSync("npm root -g", { encoding: "utf8" }).trim();
    return require(path.join(globalRoot, "playwright"));
  }
}

const { chromium } = loadPlaywright();

(async () => {
  const browser = await chromium.launch({ headless: true });
  const page = await browser.newPage({ viewport: { width: 1440, height: 960 }, deviceScaleFactor: 1 });

  const problems = [];
  page.on("console", (message) => {
    if (message.type() === "error") problems.push(`console: ${message.text()}`);
  });
  page.on("pageerror", (error) => problems.push(`pageerror: ${error.message}`));
  page.on("response", (response) => {
    if (response.status() >= 400) problems.push(`HTTP ${response.status()} ${response.url()}`);
  });

  await page.goto("http://127.0.0.1:8081/", { waitUntil: "domcontentloaded" });
  await page.waitForFunction(
    () => document.getElementById("api-status-text").textContent.includes("онлайн"),
    { timeout: 10000 }
  );
  await page.waitForSelector("#device-rows tr", { timeout: 10000 });
  await page.waitForTimeout(700);

  // Демонстрація фільтрації через query-параметри.
  await page.selectOption("#filter-type", "sensor");
  await page.waitForTimeout(700);
  await page.selectOption("#filter-type", "");
  await page.waitForTimeout(500);

  // Демонстрація створення через браузерний клієнт (CORS preflight + POST).
  await page.fill("#f-name", "Boiler Room Gateway");
  await page.fill("#f-ip", "192.168.1.20");
  await page.selectOption("#f-type", "gateway");
  await page.selectOption("#f-status", "online");
  await page.click("#submit-btn");
  await page.waitForTimeout(900);
  await page.waitForSelector("#device-rows tr", { timeout: 8000 });
  await page.waitForTimeout(500);

  await page.screenshot({ path: path.join(root, "docs", "screenshots", "06-web-panel.png") });

  // Окремий кадр для підтвердження, що панель бачить саме API на іншому порту.
  const origin = await page.evaluate(() => location.origin);
  const api = await page.evaluate(() => API);
  await browser.close();

  console.log("Panel origin:", origin);
  console.log("API origin:", api);
  console.log("Console errors:", problems.length ? problems : "none");
  process.exitCode = problems.length ? 1 : 0;
})();
