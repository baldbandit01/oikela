import assert from 'node:assert/strict';
import { mkdir, readFile } from 'node:fs/promises';
import { join } from 'node:path';

const root = new URL(process.argv[2]);
assert.equal(root.hostname, '127.0.0.1');
const { chromium } = await import(process.env.OIKELA_PLAYWRIGHT_MODULE || 'playwright-core');
const browser = await chromium.launch({ executablePath: process.env.OIKELA_GUIDED_BROWSER, args: ["--no-zygote", "--disable-gpu"] });
const output = process.env.OIKELA_GUIDED_CAPTURES;
if (output) await mkdir(output, { recursive: true });

try {
  const context = await browser.newContext({ viewport: { width: 1280, height: 1024 } });
  const page = await context.newPage();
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
  const observeForm = async (targetPage, field) => {
    const posts = [];
    targetPage.on('request', request => {
      if (request.method() === 'POST') posts.push(new URL(request.url()).pathname);
    });
    await field.evaluate(element => {
      const key = 'oikela-fixture-submit-count';
      sessionStorage.setItem(key, '0');
      element.form.addEventListener('submit', () => {
        sessionStorage.setItem(key, String(Number(sessionStorage.getItem(key)) + 1));
      });
    });
    return { posts, submits: () => targetPage.evaluate(() => Number(sessionStorage.getItem('oikela-fixture-submit-count'))) };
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
  for (const { continuationStatus, moveAway } of [
    { continuationStatus: 200, moveAway: false },
    { continuationStatus: 403, moveAway: false },
    { continuationStatus: 401, moveAway: false },
    { continuationStatus: 401, moveAway: true },
  ]) {
    const focusPage = await context.newPage();
    focusPage.on('pageerror', error => errors.push(error.message));
    let postCount = 0;
    let postStarted;
    let releasePost;
    const pendingPost = new Promise(resolve => { postStarted = resolve; });
    const delayedReply = new Promise(resolve => { releasePost = resolve; });
    await focusPage.route('**/auth/session-status', async route => {
      const extending = route.request().method() === 'POST';
      if (extending) {
        postCount++;
        postStarted();
        await delayedReply;
      }
      return route.fulfill({
        status: extending ? continuationStatus : 200,
        contentType: 'application/json',
        body: JSON.stringify({RemainingSeconds: extending && continuationStatus !== 200 ? 0 : extending ? 2700 : 120,
          CanContinue: !extending || continuationStatus === 200}),
      });
    });
    await focusPage.goto(new URL('/setup', root).href);
    const unsaved = focusPage.getByLabel('Proxmox administrator', { exact: true });
    await unsaved.fill('fixture owner');
    const probe = await observeForm(focusPage, unsaved);
    const keepWorking = focusPage.locator('.dd-session button');
    await keepWorking.waitFor();
    assert.equal(await keepWorking.innerText(), 'Keep working');
    await keepWorking.focus();
    await focusPage.keyboard.press('Enter');
    let startTimer;
    try {
      await Promise.race([pendingPost, new Promise((_, reject) => {
        startTimer = setTimeout(() => reject(new Error('native continuation POST did not start')), 8000);
      })]);
    } finally {
      clearTimeout(startTimer);
    }
    assert.equal(await keepWorking.getAttribute('aria-disabled'), 'true');
    assert.equal(await keepWorking.evaluate(element => document.activeElement === element), true);
    await focusPage.keyboard.press('Enter');
    if (moveAway) await unsaved.focus();
    assert.equal(postCount, 1, 'pending keyboard continuation sent more than one POST');
    assert.deepEqual(probe.posts, ['/auth/session-status'], 'pending continuation sent an unexpected POST');
    assert.equal(await probe.submits(), 0, 'continuation submitted the edited form');
    releasePost();
    if (continuationStatus === 200) {
      const message = focusPage.locator('.dd-session [role="status"]');
      await focusPage.getByText(/still signed in/).waitFor();
      assert.equal(await message.evaluate(element => document.activeElement === element), true);
    } else {
      const resume = focusPage.getByRole('link', { name: 'Sign in to resume setup' });
      await resume.waitFor();
      await focusPage.getByText(continuationStatus === 401 ? /Your session ended/ : /This page is out of date/).waitFor();
      assert.equal(await (moveAway ? unsaved : resume).evaluate(element => document.activeElement === element), true);
    }
    assert.equal(await keepWorking.isHidden(), true);
    assert.equal(postCount, 1, 'continuation replayed after the reply');
    assert.deepEqual(probe.posts, ['/auth/session-status'], 'continuation sent an unexpected POST after the reply');
    assert.equal(await probe.submits(), 0, 'continuation submitted the edited form after the reply');
    assert.equal(await unsaved.inputValue(), 'fixture owner');
    await focusPage.close();
  }
  await page.context().clearCookies();
  await page.goto(new URL('/setup', root).href);
  await title('Resume your setup');
  await capture('direction-d-resume.png');
  await page.getByLabel('Setup recovery password', { exact: true }).fill(password);
  await page.getByRole('button', { name: 'Resume Setup', exact: true }).click();

  await title('Connect Oikela to your home hardware');
  await capture('direction-d-connect-authorize.png');
  await page.getByLabel('Proxmox administrator', { exact: true }).fill('root@pam');
  await page.getByLabel('Existing Proxmox password').fill('fixture-password');
  const connectionProbe = await observeForm(page, page.getByLabel('Proxmox administrator', { exact: true }));
  await page.getByRole('button', { name: 'Check connection', exact: true }).click();
  await title('Choose a network for your home');
  assert.deepEqual(connectionProbe.posts, ['/proxmox/setup/connect'], 'form POST detector missed the real connection action');
  assert.equal(await connectionProbe.submits(), 1, 'form submit detector missed the real connection action');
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

  // Exercise the shipped script with native browser focus and key handling.
  const reveal = await browser.newPage();
  reveal.on('pageerror', error => errors.push(error.message));
  await reveal.setContent(`<form id="recovery-form">
    <input id="first" type="password" required>
    <button type="button" data-password-toggle="first" data-password-label="first recovery" aria-controls="first" aria-describedby="first-visibility" aria-label="Show password for first recovery" hidden>Show password</button>
    <span id="first-visibility" role="status">Password hidden.</span>
    <input id="second" type="password" required>
    <button type="button" data-password-toggle="second" data-password-label="second recovery" aria-controls="second" aria-describedby="second-visibility" aria-label="Show password for second recovery" hidden>Show password</button>
    <span id="second-visibility" role="status">Password hidden.</span>
    <button type="submit">Continue</button>
  </form>`);
  await reveal.evaluate(() => {
    window.submissions = 0;
    document.querySelector('form').addEventListener('submit', event => {
      event.preventDefault();
      window.submissions++;
    });
  });
  await reveal.addScriptTag({ content: await readFile(new URL('./setup-secrets.js', import.meta.url), 'utf8') });
  const first = reveal.locator('#first');
  const second = reveal.locator('#second');
  const firstButton = reveal.locator('button[data-password-toggle="first"]');
  const secondButton = reveal.locator('button[data-password-toggle="second"]');
  await first.fill('first fixture secret');
  await second.fill('second fixture secret');
  assert.equal(await first.getAttribute('type'), 'password');
  assert.equal(await second.getAttribute('type'), 'password');
  assert.equal(await firstButton.getAttribute('type'), 'button');
  assert.equal(await secondButton.getAttribute('type'), 'button');
  assert.equal(await firstButton.getAttribute('aria-label'), 'Show password for first recovery');
  assert.equal(await secondButton.getAttribute('aria-label'), 'Show password for second recovery');
  await first.focus();
  await reveal.keyboard.press('Tab');
  assert.equal(await firstButton.evaluate(button => document.activeElement === button), true);
  await reveal.keyboard.press('Space');
  assert.equal(await first.getAttribute('type'), 'text');
  assert.equal(await second.getAttribute('type'), 'password');
  assert.equal(await firstButton.evaluate(button => document.activeElement === button), true);
  assert.equal(await firstButton.getAttribute('aria-label'), 'Hide password for first recovery');
  assert.equal(await reveal.locator('#first-visibility').innerText(), 'Password visible.');
  await reveal.keyboard.press('Tab');
  assert.equal(await second.evaluate(field => document.activeElement === field), true);
  await reveal.keyboard.press('Tab');
  assert.equal(await secondButton.evaluate(button => document.activeElement === button), true);
  await reveal.keyboard.press('Enter');
  assert.equal(await first.getAttribute('type'), 'text');
  assert.equal(await second.getAttribute('type'), 'text');
  assert.equal(await secondButton.evaluate(button => document.activeElement === button), true);
  assert.equal(await secondButton.getAttribute('aria-label'), 'Hide password for second recovery');
  await reveal.keyboard.press('Space');
  assert.equal(await second.getAttribute('type'), 'password');
  assert.equal(await secondButton.getAttribute('aria-label'), 'Show password for second recovery');
  assert.equal(await reveal.locator('#second-visibility').innerText(), 'Password hidden.');
  assert.equal(await first.inputValue(), 'first fixture secret');
  assert.equal(await second.inputValue(), 'second fixture secret');
  assert.equal(await reveal.evaluate(() => window.submissions), 0);
  await reveal.getByRole('button', { name: 'Continue' }).click();
  assert.equal(await reveal.evaluate(() => window.submissions), 1);
  assert.deepEqual(errors, []);
  await reveal.close();
  console.log('Passed browser claim, native session continuation focus, Connect, responsive reflow, and native recovery reveal keyboard and submission checks.');
} finally {
  await browser.close();
}
