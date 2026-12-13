import { expect, test, type Page } from "@playwright/test";

const SYSTEM_ID = "sysaaaaaaaaaaaa1";

// A chart that really drew something: at least one series path with a path
// definition, not just the empty frame.
async function expectDrawnChart(page: Page, scope = page.locator("body")) {
  const paths = scope.locator("[data-chart] [data-series] path");
  await expect(paths.first()).toBeAttached({ timeout: 20_000 });
  const d = await paths.evaluateAll((els) => els.map((e) => e.getAttribute("d") ?? "").filter((v) => v.length > 10));
  expect(d.length).toBeGreaterThan(0);
}

test("Machines list shows both Beszel systems", async ({ page }) => {
  await page.goto("/hosts");
  const cards = page.locator("[data-beszel-card]");
  await expect(cards).toHaveCount(2, { timeout: 20_000 });
  await expect(cards.filter({ hasText: "smoke-host" })).toHaveCount(1);
  await expect(cards.filter({ hasText: "other-machine" })).toHaveCount(1);
});

test("a machine page renders charts with data", async ({ page }) => {
  await page.goto(`/hosts/${SYSTEM_ID}`);
  await expect(page.locator("[data-host-header] h2")).toHaveText("smoke-host", { timeout: 20_000 });
  await expect(page.locator("[data-beszel-charts] [data-chart]").first()).toBeVisible({ timeout: 20_000 });
  expect(await page.locator("[data-beszel-charts] [data-chart]").count()).toBeGreaterThan(3);
  await expectDrawnChart(page, page.locator("[data-beszel-charts]"));
  await expect(page.locator("[data-beszel-containers] [data-container='smoke-web']")).toBeVisible();
});

test("the container metrics rail opens with Beszel history", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("link", { name: "smoke-web" }).first().click();
  await expect(page).toHaveURL(/\/container\//);

  // The strip may be folded away; unfold it first.
  const show = page.getByRole("button", { name: "Show the right toolbar" });
  if (await show.isVisible().catch(() => false)) await show.click();
  await page.getByRole("button", { name: "Metrics", exact: true }).click();

  const history = page.locator("[data-beszel-container-history]");
  await expect(history).toBeVisible({ timeout: 20_000 });
  await expectDrawnChart(page, history);
});

// The main journey: Machines -> machine -> container -> its logs, then back
// through the same pages. A rebase that breaks routing or the links fails here.
test("navigation: Machines -> machine -> container logs and back", async ({ page }) => {
  await page.goto("/hosts");
  await page.locator("[data-beszel-card]").filter({ hasText: "smoke-host" }).click();
  await expect(page).toHaveURL(new RegExp(`/hosts/${SYSTEM_ID}$`));
  await expect(page.locator("[data-host-header] h2")).toHaveText("smoke-host", { timeout: 20_000 });

  await page.locator("[data-beszel-containers]").getByRole("link", { name: "smoke-web" }).click();
  await expect(page).toHaveURL(/\/container\//);
  await expect(page.getByText("smoke-log-line").first()).toBeVisible({ timeout: 30_000 });

  await page.goBack();
  await expect(page).toHaveURL(new RegExp(`/hosts/${SYSTEM_ID}$`));
  await expect(page.locator("[data-host-header] h2")).toHaveText("smoke-host");

  await page.goBack();
  await expect(page).toHaveURL(/\/hosts$/);
  await expect(page.locator("[data-beszel-card]")).toHaveCount(2);

  // The in-page way back from a machine, and the machine's own "Containers" link.
  await page.locator("[data-beszel-card]").filter({ hasText: "smoke-host" }).click();
  await page.locator("[data-host-containers]").click();
  await expect(page).toHaveURL(/\/host\//);
  await page.goBack();
  await page.getByRole("link", { name: "Machines" }).first().click();
  await expect(page).toHaveURL(/\/hosts$/);
});
