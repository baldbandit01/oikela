import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {test} from "node:test";
import {runInNewContext} from "node:vm";

const source = readFileSync(new URL("../internal/resident/photos-progress.js", import.meta.url), "utf8");

test("Photos announces pending consent once and accepts a new submission after Back", () => {
  const window = new EventTarget();
  const attributes = new Map();
  const button = {
    hasAttribute: key => attributes.has(key),
    setAttribute: (key, value) => attributes.set(key, value),
    removeAttribute: key => attributes.delete(key),
  };
  const status = {textContent: ""};
  const form = Object.assign(new EventTarget(), {
    dataset: {photos: "Checking authorization"},
    querySelector: selector => ({'[role="status"]': status, 'button[name="action"]': button})[selector],
  });
  const document = {querySelector: selector => selector === "form[data-photos]" ? form : null};
  runInNewContext(source, {document, window});
  const submit = () => form.dispatchEvent(new Event("submit", {cancelable: true}));
  assert.equal(submit(), true);
  assert.equal(status.textContent, form.dataset.photos);
  assert.equal(attributes.get("aria-disabled"), "true");
  assert.equal(attributes.has("disabled"), false);
  assert.equal(submit(), false);
  window.dispatchEvent(new Event("pageshow"));
  assert.equal(attributes.size, 0);
  assert.equal(status.textContent, "");
  assert.equal(submit(), true);
});
