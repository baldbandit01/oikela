import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {test} from "node:test";
import {runInNewContext} from "node:vm";

const script = readFileSync(new URL("../internal/resident/setup-session.js", import.meta.url), "utf8");
const flush = () => new Promise(resolve => setImmediate(resolve));
function fixture(pathname = "/setup", hasForm = true) {
  const pending = [];
  const events = {};
  let notice;
  const element = () => Object.assign(new EventTarget(), {
    setAttribute(name, value) { this[name] = value; },
    append(...elements) { this.children = elements; },
  });
  const main = {
    prepend(node) { notice = node; },
    querySelector(selector) {
      assert.equal(selector, 'input[type="hidden"][name="csrf"]');
      return hasForm ? {value: "fixture"} : null;
    },
  };
  runInNewContext(script, {
    URLSearchParams,
    document: {querySelector: () => main, createElement: element},
    location: {pathname},
    window: {addEventListener(name, handler) { events[name] = handler; }},
    setInterval(fn, delay) { assert.equal(delay, 30000); events.poll = fn; },
    fetch(path, options) {
      assert.equal(path, "/auth/session-status");
      assert.equal(options.credentials, "same-origin");
      assert.equal(options.cache, "no-store");
      return new Promise((resolve, reject) => pending.push({
        options, reject,
        reply(seconds, canContinue = false, status = 200) {
          resolve({ok: status === 200, status, json: async () => ({RemainingSeconds: seconds, CanContinue: canContinue})});
          return flush();
        },
      }));
    },
  });
  const [message, button, resume] = notice?.children ?? [];
  return {notice, message, button, resume, pending, events};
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
  assert.equal(button.disabled, false);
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
