// Captures docs/images from the web build of the app.
//
//   1. serve the API with CORS allowing the static host, e.g.
//      TENURE_ALLOWED_ORIGINS=http://localhost:4173
//   2. EXPO_PUBLIC_API_URL=http://localhost:8099 npx expo export --platform web --output-dir dist
//   3. serve dist on http://localhost:4173
//   4. seed a demo account (demo@tenure.dev) with a few resources and one
//      booking on Studio B for the next day at 11:00, then:
//      node scripts/capture-screens.mjs
//
// Run it against a freshly seeded database: the sequence expects 11:00 to be
// taken and 13:00 to be free, and it leaves a pending hold behind.
//
// The screenshots are the real components driving the real API. They are web
// rendering, not device captures; see the Screens section of the README.

import puppeteer from 'puppeteer-core';
import fs from 'node:fs';
import { fileURLToPath } from 'node:url';

const out = fileURLToPath(new URL('../../docs/images', import.meta.url));
fs.mkdirSync(out, { recursive: true });

const browser = await puppeteer.launch({
  executablePath: '/usr/bin/google-chrome',
  headless: 'new',
  args: ['--no-sandbox', '--disable-dev-shm-usage', '--font-render-hinting=none'],
});
const page = await browser.newPage();
await page.setViewport({ width: 390, height: 844, deviceScaleFactor: 2 });

const shot = async (name) => {
  await new Promise((r) => setTimeout(r, 700));
  await page.screenshot({ path: `${out}/${name}.png` });
  console.log('shot', name);
};
const waitText = async (pattern, label) => {
  await page.waitForFunction(
    (src) => new RegExp(src, 'i').test(document.body.innerText),
    { timeout: 15000 },
    pattern,
  );
  console.log('at', label);
};
const clickText = async (pattern) => {
  const res = await page.evaluate((src) => {
    const re = new RegExp(src, 'i');
    const el = Array.from(document.querySelectorAll('[role="button"]')).find((b) => re.test(b.textContent || ''));
    if (!el) return 'NO_MATCH';
    el.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    return 'OK';
  }, pattern);
  console.log('click', pattern, res);
  return res;
};

await page.goto('http://localhost:4173', { waitUntil: 'networkidle2' });
await waitText('sign in', 'sign-in');
await shot('01-sign-in');

const inputs = await page.$$('input');
await inputs[0].type('demo@tenure.dev');
await inputs[1].type('demo-tenure-pass');
await shot('02-sign-in-filled');

await clickText('^\\s*sign in\\s*$');
await waitText('my bookings', 'resources');
await shot('03-resources');

await clickText('studio b');
await waitText('hold ttl', 'resource');
await clickText('sat 12');
await clickText('^\\s*11:00\\s*$');
await waitText('sat 12 11:00', 'selection');
await shot('04-resource');

// The seeded booking already occupies SAT 12 11:00, so the API refuses this
// hold with a conflict. Capture the refusal, then move to a free slot.
await clickText('hold this slot');
await new Promise((r) => setTimeout(r, 2500));
await shot('05-slot-taken');

// A refused hold leaves the screen in its unavailable state, so reload for a
// clean run at a free slot.
await page.goto('http://localhost:4173', { waitUntil: 'networkidle2' });
await new Promise((r) => setTimeout(r, 1200));
if (/sign in/i.test(await page.evaluate(() => document.body.innerText))) {
  const again = await page.$$('input');
  await again[0].type('demo@tenure.dev');
  await again[1].type('demo-tenure-pass');
  await clickText('^\\s*sign in\\s*$');
}
await waitText('my bookings', 'resources again');
await clickText('studio b');
await waitText('hold ttl', 'resource again');
await clickText('sat 12');
await clickText('^\\s*13:00\\s*$');
await waitText('sat 12 13:00', 'free selection');
await clickText('hold this slot');
await waitText('confirm booking', 'booking');
await shot('06-booking');

await clickText('back to bookings');
await waitText('my bookings', 'bookings');
await shot('07-bookings');

await browser.close();
