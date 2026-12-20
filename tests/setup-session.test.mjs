import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {test} from "node:test";
import {runInNewContext} from "node:vm";

const script = readFileSync(new URL("../internal/resident/setup-session.js", import.meta.url), "utf8");
const flush = () => new Promise(resolve => setImmediate(resolve));
function fixture(pathname = "/setup", hasForm = true) {
  const pending = [];
  const timers = new Set();
  const events = {
    async timeout() {
      for (const fn of [...timers]) fn();
      await flush();
    },
  };
  let notice;
  const document = {activeElement: null, querySelector: () => main, createElement: () => element()};
  const element = () => Object.assign(new EventTarget(), {
    focus() { document.activeElement = this; },
    setAttribute(name, value) { this[name] = value; },
    append(...elements) { this.children = elements; },
  });
  const controls = [];
  const main = {
    querySelectorAll(selector) {
      assert.equal(selector, "button[data-reveal]");
      return controls;
    },
    prepend(node) { notice = node; },
    querySelector(selector) {
      assert.equal(selector, 'input[type="hidden"][name="csrf"]');
      return hasForm ? {value: "fixture"} : null;
    },
  };
  runInNewContext(script, {
    URLSearchParams, AbortController, Event,
    setTimeout(fn, delay) {
      assert.ok(delay > 0 && delay < 30000);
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
      return new Promise((resolve, reject) => {
        const aborted = new Promise((_, fail) => {
          options.signal?.addEventListener("abort", () => fail(new Error("timeout")));
        });
        aborted.catch(reject);
        pending.push({
          options, reject,
          stallBody() {
            resolve({ok: true, status: 200, json: () => aborted});
            return flush();
          },
          reply(seconds, canContinue = false, status = 200) {
            resolve({ok: status === 200, status, json: async () => ({RemainingSeconds: seconds, CanContinue: canContinue})});
            return flush();
          },
        });
      });
    },
  });
  const [message, button, resume] = notice?.children ?? [];
  return {controls, timers, document, notice, message, button, resume, pending, events};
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

test("keeping the session moves keyboard focus to a persistent response", async () => {
  const {document, notice, message, button, pending, events} = fixture();
  await pending.shift().reply(180, true);
  button.focus();
  button.dispatchEvent(new Event("click"));
  assert.equal(button["aria-disabled"], "true");
  assert.ok(!button.disabled);
  await pending.shift().reply(2700);
  assert.equal(document.activeElement, message);
  assert.equal(message.tabIndex, -1);
  events.poll();
  await pending.shift().reply(2600);
  assert.ok(!notice.hidden);
  document.activeElement = {};
  events.poll();
  await pending.shift().reply(2500);
  assert.ok(notice.hidden);
});

test("expiry redirects focus only if the continuation control disappears under it", async () => {
  for (const moveAway of [true, false]) {
    const {document, button, resume, message, pending} = fixture();
    const field = {};
    document.activeElement = field;
    await pending.shift().reply(120, true);
    assert.equal(document.activeElement, field);
    button.focus();
    button.dispatchEvent(new Event("click"));
    if (moveAway) document.activeElement = field;
    await pending.shift().reply(0, false, 403);
    assert.equal(document.activeElement, moveAway ? field : resume);
    assert.ok(message.id);
    assert.equal(resume["aria-describedby"], message.id);
  }
});

test("a different tab extending the session cannot hide the focused control", async () => {
  const {document, button, message, notice, events, pending} = fixture();
  await pending.shift().reply(90, true);
  button.focus();
  events.poll();
  await pending.shift().reply(2700);
  assert.equal(document.activeElement, message);
  assert.ok(!notice.hidden);
  assert.match(message.textContent, /signed in/);
});

test("a stalled continuation releases the button and never automatically resends a POST", async () => {
  for (const body of [false, true]) {
    const {button, pending, events, timers, message, resume, document} = fixture();
    await pending.shift().reply(120, true);
    button.focus();
    button.dispatchEvent(new Event("click"));
    const click = pending.shift();
    if (body) await click.stallBody();
    await events.timeout();
    assert.equal(button["aria-disabled"], "false");
    assert.equal(document.activeElement, button);
    assert.match(message.textContent, /connection/);
    assert.equal(timers.size, 0);
    events.poll();
    const poll = pending.shift();
    assert.equal(poll.options.body, undefined);
    await poll.reply(0, false, 401);
    assert.equal(document.activeElement, resume);
    await click.reply(2700);
    assert.equal(resume.hidden, false);
    assert.equal(pending.length, 0);
  }
});

test("a lost initial check gives notice without moving focus or offering an unverified extension", async () => {
  const {notice, message, button, events, pending, document, timers} = fixture();
  const field = {};
  document.activeElement = field;
  pending.shift().reject(new Error("offline"));
  await flush();
  assert.equal(notice.hidden, false);
  assert.match(message.textContent, /connection/);
  assert.equal(document.activeElement, field);
  assert.ok(button.hidden);
  events.poll();
  await pending.shift().reply(2700);
  assert.ok(notice.hidden);
  assert.equal(timers.size, 0);
});

test("reconnection updates the status even when the message still has focus", async () => {
  const {message, button, events, pending, document} = fixture();
  await pending.shift().reply(120, true);
  button.focus();
  button.dispatchEvent(new Event("click"));
  await pending.shift().reply(2700);
  events.poll();
  pending.shift().reject(new Error("offline"));
  await flush();
  assert.match(message.textContent, /connection/);
  events.poll();
  await pending.shift().reply(2600);
  assert.equal(document.activeElement, message);
  assert.match(message.textContent, /still signed in/);
});

test("an expired or stale setup masks revealed fields without moving focus or losing input", async () => {
  const visibility = readFileSync(new URL("../internal/resident/password-visibility.js", import.meta.url), "utf8");
  for (const reason of ["expired", "stale", "before load"]) {
    const {controls, pending, document, button, events, resume} = fixture();
    const form = new EventTarget();
    const field = {type: "password", value: "synthetic fixture", form};
    const attrs = {"aria-controls": "fixture"};
    const reveal = Object.assign(new EventTarget(), {
      form, dataset: {reveal: "owner password"},
      getAttribute: key => attrs[key],
      setAttribute: (key, value) => { attrs[key] = value; },
    });
    controls.push(reveal);
    const click = () => reveal.dispatchEvent(new Event("click"));
    if (reason === "before load") await pending.shift().reply(0, false, 401);
    const page = Object.assign(new EventTarget(), {
      querySelectorAll: () => controls, getElementById: () => field,
    });
    runInNewContext(visibility, {document: page, window: new EventTarget()});
    document.activeElement = field;
    if (reason !== "before load") {
      click();
      await pending.shift().reply(120, true);
      assert.equal(field.type, "text");
      if (reason === "expired") events.poll();
      else button.dispatchEvent(new Event("click"));
      await pending.shift().reply(0, false, reason === "expired" ? 401 : 403);
    }
    assert.equal(resume.hidden, false);
    assert.equal(field.type, "password");
    assert.equal(attrs["aria-pressed"], "false");
    assert.equal(attrs["aria-disabled"], "true");
    assert.equal(reveal.textContent, "Hidden");
    assert.equal(attrs["aria-label"], "Hidden owner password");
    click();
    assert.equal(field.type, "password");
    assert.equal(field.value, "synthetic fixture");
    assert.equal(document.activeElement, field);
  }
});
