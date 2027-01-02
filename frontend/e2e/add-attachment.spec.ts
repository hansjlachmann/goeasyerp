import { test, expect } from "@playwright/test";

// Navigate's Add Attachment (Alt+J) on a posted document of the demo data: refused without a
// document, several files at once with one refused, and a later file from the keyboard. Needs the
// backend with demo data and E2E_PASSWORD, as card-focus.spec.ts; skipped without them.
const user = process.env.E2E_USER || "ADMIN";
const password = process.env.E2E_PASSWORD || "";

test.skip(!password, "needs the backend with demo data (E2E_PASSWORD)");

test("files are added to a posted document from Navigate", async ({ page, request }) => {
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

  const list = await page.request.get("/api/tables/G_L_Entry/list?page_id=20&page_size=1");
  const entry = (await list.json()).data.records[0];
  const date = String(entry.posting_date).slice(0, 10);

  // other contents on every run: the same file twice on a document is refused
  const run = Date.now();
  const file = (name: string, text: string) => ({ name, mimeType: "text/plain", buffer: Buffer.from(`${text} ${run}`) });
  const button = page.locator("button", { hasText: "Add Attachment" }).first();
  const line = page.locator("tbody tr", { hasText: "Document Attachment" });
  const count = async () => ((await line.count()) ? Number(await line.locator("td").last().innerText()) : 0);

  await test.step("refused without a document", async () => {
    await page.goto("/pages/344");
    await button.click();
    await expect(page.getByText("Fill in both Document No. and Posting Date")).toBeVisible();
    await page.keyboard.press("Escape");
  });

  let before = 0;
  await test.step("several files, one refused, right after typing the document no.", async () => {
    await page.goto(`/pages/344?document_no=${encodeURIComponent(entry.document_no)}&posting_date=${date}`);
    await expect(page.locator("tbody tr", { hasText: "G/L Entry" })).toBeVisible();
    before = await count();
    await page.goto(`/pages/344?posting_date=${date}`);
    await page.locator('[data-header-param="document_no"]').fill(entry.document_no);
    const [chooser] = await Promise.all([page.waitForEvent("filechooser"), button.click()]);
    expect(chooser.isMultiple()).toBe(true);
    await chooser.setFiles([file("one.txt", "one"), file("again.txt", "one"), file("two.txt", "two")]);
    await expect(page.getByText(/again\.txt/)).toBeVisible();
    await expect.poll(count).toBe(before + 2);
  });

  await test.step("a later file with Alt+J", async () => {
    await page.locator('[data-header-param="document_no"]').focus();
    const [chooser] = await Promise.all([page.waitForEvent("filechooser"), page.keyboard.press("Alt+J")]);
    await chooser.setFiles([file("three.txt", "three")]);
    await expect.poll(count).toBe(before + 3);
  });
});
