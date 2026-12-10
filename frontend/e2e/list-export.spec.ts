import { test, expect } from "@playwright/test";
import fs from "fs";

// List export (Export menu, Alt+Shift+X) on the demo data's Customer List: an Excel workbook from
// the button, a CSV of two selected rows from the keyboard. Needs the backend with demo data and
// E2E_PASSWORD, as card-focus.spec.ts; skipped without them.
const user = process.env.E2E_USER || "ADMIN";
const password = process.env.E2E_PASSWORD || "";

test.skip(!password, "needs the backend with demo data (E2E_PASSWORD)");

test("the Customer List exports to Excel and CSV", async ({ page, request }) => {
  const init = await request.post("/api/auth/init", {
    data: { user_id: user, user_name: user, email: "", password, setup_token: process.env.SETUP_TOKEN ?? "" },
  });
  expect([200, 403]).toContain(init.status());

  await page.goto("/login");
  await page.fill("#userid", user);
  await page.fill("#password", password);
  await page.waitForLoadState("networkidle");
  await page.click(".login-button");
  await page.waitForURL((u) => !u.pathname.startsWith("/login"), { timeout: 15000 });

  await page.goto("/pages/22");
  await expect(page).toHaveURL(/\/pages\/22/);
  await page.waitForSelector("tbody tr", { timeout: 20000 });
  const rows = await page.locator("tbody tr").count();
  expect(rows, "the demo data has customers").toBeGreaterThan(2);

  await test.step("Excel from the Export button", async () => {
    await page.locator("button", { hasText: "Export" }).first().click();
    const [download] = await Promise.all([
      page.waitForEvent("download"),
      page.getByText("Excel Workbook (.xlsx)").click(),
    ]);
    expect(download.suggestedFilename()).toMatch(/^Customer List \d{4}-\d{2}-\d{2}\.xlsx$/);
    const data = fs.readFileSync(await download.path());
    expect(data.subarray(0, 2).toString()).toBe("PK"); // a zip: the workbook
    expect(data.length).toBeGreaterThan(2000);
  });

  await test.step("CSV of two selected rows with Alt+Shift+X", async () => {
    await page.locator("tbody tr").nth(0).click();
    await page.keyboard.press("Shift+ArrowDown");
    await page.keyboard.press("Alt+Shift+X");
    const [download] = await Promise.all([
      page.waitForEvent("download"),
      page.getByText("CSV (.csv)").click(),
    ]);
    const text = fs.readFileSync(await download.path(), "utf8");
    const lines = text.replace(/^\uFEFF/, "").trim().split("\r\n");
    expect(lines[0]).toContain("No.");
    expect(lines.length, "the heading and the two selected rows").toBe(3);
  });
});
