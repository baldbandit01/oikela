import assert from 'node:assert/strict';
import { mkdir } from 'node:fs/promises';
import { join } from 'node:path';

const root = new URL(process.argv[2]);
assert.equal(root.hostname, '127.0.0.1');
const { chromium } = await import(process.env.OIKELA_PLAYWRIGHT_MODULE || 'playwright-core');
const browser = await chromium.launch({ executablePath: process.env.OIKELA_GUIDED_BROWSER, args: ["--no-zygote", "--disable-gpu"] });
const output = process.env.OIKELA_GUIDED_CAPTURES;
if (output) await mkdir(output, { recursive: true });

try {
  const page = await browser.newPage({ viewport: { width: 1280, height: 1024 } });
  page.setDefaultTimeout(8000);
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.route('**/*', route => {
    if (new URL(route.request().url()).origin === root.origin) return route.continue();
    errors.push('Unexpected external request');
    return route.abort();
  });
  const title = async name => page.getByRole('heading', { level: 1, name, exact: true }).waitFor();
  const capture = async name => {
    if (output) await page.screenshot({ path: join(output, name), fullPage: true });
  };

  await page.goto(new URL('/claim', root).href);
  await title('Claim your installation');
  await page.evaluate(() => document.fonts.ready);
  await capture('direction-d-claim-application.png');
  for (const [selector, x, y, width] of [
    ['.dd-steps', 160, 121, 960],
    ['.dd-columns > section', 160, 193, 547],
    ['.dd-columns > aside', 739, 193, 381],
  ]) {
    const bounds = await page.locator(selector).boundingBox();
    assert.ok(Math.abs(bounds.x - x) < 2 && Math.abs(bounds.y - y) < 2 &&
      Math.abs(bounds.width - width) < 2, `Claim differs from Stitch at ${selector}: ${JSON.stringify(bounds)}`);
  }
  await page.getByLabel('32-Character Claim Code').fill(process.env.OIKELA_FIXTURE_CLAIM);
  await page.getByRole('button', { name: 'Claim Installation' }).click();
  await title('Save your setup recovery password');
  const password = await page.locator('.claim-credentials code').innerText();
  await page.getByRole('link', { name: 'Continue setup' }).click();
  await title('Connect Oikela to your home hardware');
  await page.context().clearCookies();
  await page.goto(new URL('/setup', root).href);
  await title('Resume your setup');
  await capture('direction-d-resume.png');
  await page.getByLabel('Setup recovery password', { exact: true }).fill(password);
  await page.getByRole('button', { name: 'Resume Setup', exact: true }).click();

  await title('Connect Oikela to your home hardware');
  await capture('direction-d-connect-authorize.png');
  await page.getByLabel('Proxmox administrator').fill('root@pam');
  await page.getByLabel('Existing Proxmox password').fill('fixture-password');
  await page.getByRole('button', { name: 'Check connection', exact: true }).click();
  await title('Choose a network for your home');
  await capture('direction-d-connect-network.png');
  await page.getByText('Preview a dedicated network', { exact: true }).click();
  await page.getByLabel('Reserved IPv4 network').fill('10.244.6.0/28');
  await page.getByRole('button', { name: 'Preview network' }).click();
  await page.getByText('10.244.6.2', { exact: true }).waitFor();
  assert.equal(await page.getByLabel('Network', { exact: true }).inputValue(), 'localnetwork/vmbr0');
  await page.getByRole('button', { name: 'Continue with this network' }).click();
  await page.getByRole('button', { name: 'Review connection permissions' }).click();
  await title('Review how Oikela will prepare your home');
  await capture('direction-d-connect-review.png');
  await page.getByRole('button', { name: 'Approve connection permissions' }).click();

  await title('Hardware connection saved');
  await page.getByText('Advanced network settings · Check a reserved address', { exact: true }).click();
  await page.getByRole('radio', { name: 'Adopt my existing address plan' }).check();
  await page.getByRole('textbox', { name: 'Network plan', exact: true }).fill('192.0.2.20/24 192.0.2.1 192.0.2.100-192.0.2.200');
  await page.getByText('The network owner set aside the imported address', { exact: false }).click();
  await page.getByText('I confirmed that management access is private', { exact: false }).click();
  await page.getByRole('button', { name: 'Check my network' }).click();
  await title('Connection checks passed');
  assert.match(await page.locator('.dd-result-list').innerText(), /Owner confirmed/);
  assert.match(await page.locator('main').innerText(), /End-to-end connectivity still needs to be verified/);
  await capture('direction-d-connect-ready.png');
  assert.equal(await page.getByRole('link', { name: 'Review a test workload' }).count(), 0);
  await page.getByText('Technical connection and verification details', { exact: true }).click();
  await page.getByRole('link', { name: 'Open technical tools' }).click();
  await page.getByRole('heading', { name: 'Plan your first workload' }).waitFor();
  assert.match(await page.locator('#workload-plan').innerText(), /192\.0\.2\.20\/24/);

  await page.getByRole('link', { name: 'Return to setup' }).click();
  await title('Connection checks passed');
  await page.evaluate(() => document.fonts.ready);
  assert.ok(await page.evaluate(() => [...document.fonts].some(face => face.family === 'Outfit' && face.status === 'loaded')));
  for (const width of [320, 390, 768, 1280]) {
    await page.setViewportSize({ width, height: 850 });
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `horizontal overflow at ${width}px`);
  }
  await page.setViewportSize({ width: 390, height: 850 });
  await page.emulateMedia({ colorScheme: 'dark' });
  await page.reload();
  await title('Connection checks passed');
  await page.keyboard.press('Tab');
  assert.equal(await page.locator(':focus').innerText(), 'Review environment preparation');
  await page.keyboard.press('Tab');
  assert.match(await page.locator(':focus').innerText(), /Update details or run the checks again/);
  await capture('direction-d-connect-ready-mobile-dark.png');
  assert.deepEqual(errors, []);
  console.log('Passed browser claim, Connect, network plan adoption, saved results and technical access, responsive reflow, dark mode and keyboard focus.');
} finally {
  await browser.close();
}
