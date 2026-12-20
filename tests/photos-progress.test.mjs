import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {test} from "node:test";
import {runInNewContext} from "node:vm";

const source = readFileSync(new URL("../internal/resident/photos-progress.js", import.meta.url), "utf8");

function fixture() {
  const window = new EventTarget();
  const attributes = new Map();
  const button = {
    hasAttribute: key => attributes.has(key),
    setAttribute: (key, value) => attributes.set(key, value),
    removeAttribute: key => attributes.delete(key),
  };
  const status = {textContent: ""};
  const check = {hidden: true};
  const form = Object.assign(new EventTarget(), {
    dataset: {photos: "Checking authorization"},
    querySelector: selector => ({
      '[role="status"]': status, 'button[name="action"]': button, "[data-check-photos]": check,
    })[selector],
  });
  const document = {querySelector: selector => selector === "form[data-photos]" ? form : null};
  const timers = new Set();
  runInNewContext(source, {
    document, window,
    setTimeout(fn, delay) {
      assert.equal(delay, 15000);
      timers.add(fn);
      return fn;
    },
    clearTimeout(fn) { timers.delete(fn); },
  });
  const submit = () => form.dispatchEvent(new Event("submit", {cancelable: true}));
  const show = persisted => window.dispatchEvent(Object.assign(new Event("pageshow"), {persisted}));
  return {window, attributes, status, check, form, timers, submit, show};
}

test("Photos announces pending consent once and accepts a new submission after Back", () => {
  const {window, attributes, status, form, timers, submit, show, check} = fixture();
  assert.equal(submit(), true);
  assert.equal(status.textContent, form.dataset.photos);
  assert.equal(attributes.get("aria-disabled"), "true");
  assert.equal(attributes.has("disabled"), false);
  assert.equal(submit(), false);
  window.dispatchEvent(new Event("pagehide"));
  assert.equal(timers.size, 0);
  show(true);
  assert.equal(attributes.size, 0);
  assert.match(status.textContent, /check/i);
  assert.equal(check.hidden, false);
  assert.equal(submit(), true);
  assert.equal(check.hidden, true);
});

test("a late initial pageshow cannot unlock a pending submission", () => {
  const {submit, show, status, form} = fixture();
  assert.ok(submit());
  show(false);
  assert.equal(submit(), false);
  assert.equal(status.textContent, form.dataset.photos);
});

test("a missing response offers a status check without resending consent", () => {
  const {submit, timers, status, check} = fixture();
  assert.ok(submit());
  assert.equal(submit(), false);
  assert.equal(timers.size, 1);
  assert.equal(check.hidden, true);
  for (const fn of timers) fn();
  assert.equal(check.hidden, false);
  assert.match(status.textContent, /waiting/i);
  assert.equal(submit(), false);
});

test("Back before submission does not announce a pending operation", () => {
  const {show, check, status, submit} = fixture();
  show(true);
  assert.ok(check.hidden);
  assert.equal(status.textContent, "");
  assert.ok(submit());
});
