import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {test} from "node:test";
import {runInNewContext} from "node:vm";

const script = readFileSync(new URL("../internal/resident/setup-session.js", import.meta.url), "utf8");
const flush = () => new Promise(resolve => setImmediate(resolve));
function fixture(pathname = "/setup", hasForm = true) {
  const pending = [];
  const timers = new Set();
  const events = {async timeout() {
    for (const fn of [...timers]) fn();
    await flush();
  }};
  let notice;
  const element = () => Object.assign(new EventTarget(), {
    setAttribute(name, value) { this[name] = value; },
    append(...elements) { this.children = elements; },
    focus() { document.activeElement = this; },
  });
  const main = {
    prepend(node) { notice = node; },
    querySelector(selector) {
      assert.equal(selector, 'input[type="hidden"][name="csrf"]');
      return hasForm ? {value: "fixture"} : null;
    },
  };
  const document = {activeElement: null, querySelector: () => main, createElement: element};
  runInNewContext(script, {
    URLSearchParams, AbortController,
    setTimeout(fn, delay) {
      assert.equal(delay, 15000);
      timers.add(fn);
      return fn;
    },
    clearTimeout(fn) { timers.delete(fn); },
    document,
    location: {pathname},
    window: {addEventListener(name, handler) { events[name] = handler; }},
    setInterval(fn, delay) { assert.equal(delay, 30000); events.poll = fn; },
    fetch(path, options) {
      assert.equal(path, "/auth/session-status");
      assert.equal(options.credentials, "same-origin");
      assert.equal(options.cache, "no-store");
      return new Promise((resolve, reject) => pending.push({
        options, reject,
        stallBody() {
          resolve({ok: true, status: 200, json: () => new Promise(done => { this.resolveBody = done; })});
          return flush();
        },
        reply(seconds, canContinue = false, status = 200) {
          resolve({ok: status === 200, status, json: async () => ({RemainingSeconds: seconds, CanContinue: canContinue})});
          return flush();
        },
      }));
    },
  });
  const [message, button, resume] = notice?.children ?? [];
  return {document, timers, notice, message, button, resume, pending, events};
}

test("explicit continuation ignores an older poll and never submits setup fields", async () => {
  const {notice, message, button, pending, events} = fixture();
  await pending.shift().reply(301);
  assert.ok(notice.hidden);
  events.poll();
  await pending.shift().reply(300, true);
  assert.equal(message.role, "status");
  assert.match(message.textContent, /5 minutes/);
  assert.equal(button.type, "button");
  assert.equal(button.hidden, false);
  events.poll();
  const late = pending.shift();
  button.dispatchEvent(new Event("click"));
  button.dispatchEvent(new Event("click"));
  events.poll();
  assert.equal(pending.length, 1);
  const click = pending.shift();
  assert.equal(click.options.method, "POST");
  assert.equal(String(click.options.body), "action=continue&csrf=fixture");
  await click.reply(2700);
  await late.reply(0, false, 401);
  assert.match(message.textContent, /still signed in/);
  assert.ok(button.hidden);
  events.pageshow({persisted: true});
  const restored = pending.shift();
  assert.equal(restored.options.body, undefined);
  await restored.reply(2699);
  assert.ok(notice.hidden);
});

test("absolute deadline and expiry require sign-in without a silent refresh", async () => {
  const {message, button, resume, pending, events} = fixture();
  await pending.shift().reply(60);
  assert.ok(button.hidden);
  assert.match(message.textContent, /sign in again/);
  events.poll();
  await pending.shift().reply(0, false, 401);
  assert.equal(resume.hidden, false);
  assert.equal(resume.href, "/setup/resume");
  assert.match(message.textContent, /Unsaved changes/);
  events.poll();
  assert.equal(pending.length, 0);
});

test("a disconnected controller allows retry, a stale page requires resuming", async () => {
  const {message, button, resume, pending} = fixture();
  await pending.shift().reply(90, true);
  button.dispatchEvent(new Event("click"));
  pending.shift().reject(new Error("offline"));
  await flush();
  assert.match(message.textContent, /connection/);
  assert.equal(button["aria-disabled"], "false");
  button.dispatchEvent(new Event("click"));
  await pending.shift().reply(0, false, 403);
  assert.match(message.textContent, /out of date/);
  assert.ok(button.hidden);
  assert.equal(resume.hidden, false);
});

test("no extension without a form or on recovery check and Welcome", async () => {
  const page = fixture("/setup", false);
  await page.pending.shift().reply(90, true);
  assert.ok(page.button.hidden);
  for (const path of ["/setup/recovery-check", "/setup/welcome"]) {
    assert.equal(fixture(path).pending.length, 0);
  }
});

test("stalled continuation before headers or during body parsing permits read-only recovery", async () => {
  for (const body of [false, true]) {
    const {document, timers, message, button, resume, pending, events} = fixture();
    const field = {value: "unsaved edit"};
    document.activeElement = field;
    await pending.shift().reply(120, true);
    button.dispatchEvent(new Event("click"));
    const click = pending.shift();
    if (body) await click.stallBody();
    assert.equal(button["aria-disabled"], "true");
    assert.ok(!button.disabled);
    await events.timeout();
    assert.equal(button["aria-disabled"], "false");
    assert.match(message.textContent, /connection/);
    assert.equal(document.activeElement, field);
    assert.equal(field.value, "unsaved edit");
    assert.equal(timers.size, 0);
    events.poll();
    const poll = pending.shift();
    assert.equal(poll.options.method, undefined);
    await poll.reply(0, false, 401);
    assert.equal(resume.hidden, false);
    assert.equal(button.hidden, true);
    assert.match(message.textContent, /session ended/);
    if (body) click.resolveBody({RemainingSeconds: 2700, CanContinue: true});
    await click.reply(2700);
    assert.equal(resume.hidden, false, "late success must not undo expiry");
    assert.equal(button.hidden, true);
    assert.match(message.textContent, /session ended/);
    assert.equal(pending.length, 0, "poll must not replay continuation");
  }
});

test("an uncertain continuation can be retried explicitly without submitting form fields", async () => {
  const {document, message, button, resume, pending, events} = fixture();
  const field = {value: "unsaved edit"};
  document.activeElement = field;
  await pending.shift().reply(120, true);
  button.dispatchEvent(new Event("click"));
  const first = pending.shift();
  await events.timeout();
  button.dispatchEvent(new Event("click"));
  const retry = pending.shift();
  assert.equal(retry.options.method, "POST");
  assert.equal(String(retry.options.body), "action=continue&csrf=fixture");
  await retry.reply(2700);
  assert.match(message.textContent, /still signed in/);
  assert.equal(button.hidden, true);
  assert.equal(resume.hidden, true);
  await first.reply(0, false, 403);
  assert.match(message.textContent, /still signed in/);
  assert.equal(button.hidden, true);
  assert.equal(resume.hidden, true);
  assert.equal(document.activeElement, field);
  assert.equal(field.value, "unsaved edit");
});

test("continuation keeps focus on the response until the person returns to the form", async () => {
  const {document, notice, message, button, pending, events} = fixture();
  await pending.shift().reply(180, true);
  button.focus();
  button.dispatchEvent(new Event("click"));
  assert.equal(button["aria-disabled"], "true");
  assert.ok(!button.disabled);
  await pending.shift().reply(2700);
  assert.equal(document.activeElement, message);
  assert.equal(message.tabIndex, -1);
  assert.equal(button["aria-describedby"], message.id);
  events.poll();
  await pending.shift().reply(2600);
  assert.ok(!notice.hidden);
  document.activeElement = {value: "unsaved edit"};
  events.poll();
  await pending.shift().reply(2500);
  assert.ok(notice.hidden);
});

test("expiry redirects focus only when the focused continuation control disappears", async () => {
  for (const moveAway of [true, false]) {
    const {document, button, resume, message, pending} = fixture();
    const field = {value: "unsaved edit"};
    document.activeElement = field;
    await pending.shift().reply(120, true);
    assert.equal(document.activeElement, field);
    button.focus();
    button.dispatchEvent(new Event("click"));
    if (moveAway) document.activeElement = field;
    await pending.shift().reply(0, false, 403);
    assert.equal(document.activeElement, moveAway ? field : resume);
    assert.equal(field.value, "unsaved edit");
    assert.equal(resume["aria-describedby"], message.id);
  }
});

test("another tab extending the session does not hide the focused control", async () => {
  const {document, button, message, notice, events, pending} = fixture();
  await pending.shift().reply(90, true);
  button.focus();
  events.poll();
  await pending.shift().reply(2700);
  assert.equal(document.activeElement, message);
  assert.ok(!notice.hidden);
  assert.match(message.textContent, /signed in/);
});
