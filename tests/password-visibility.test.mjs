import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {test} from "node:test";
import {runInNewContext} from "node:vm";

const source = readFileSync(new URL("../internal/resident/password-visibility.js", import.meta.url), "utf8");

// Exercise the script's event contract without requiring a browser.
test("each reveal control belongs to one field and resets on navigation", () => {
  const form = new EventTarget();
  const window = new EventTarget();
  const fields = new Map();
  const buttons = ["owner password", "owner password confirmation"].map((name, i) => {
    const id = "field-" + i;
    fields.set(id, {type: "password", form, value: "fixture " + i});
    const attrs = {"aria-controls": id};
    return Object.assign(new EventTarget(), {
      form, dataset: {reveal: name}, hidden: true,
      getAttribute: key => attrs[key],
      setAttribute: (key, value) => {attrs[key] = value;},
    });
  });
  const document = Object.assign(new EventTarget(), {
    hidden: false, querySelectorAll: () => buttons, getElementById: id => fields.get(id),
  });
  runInNewContext(source, {window, document});
  const [first, second] = buttons;
  const click = button => button.dispatchEvent(new Event("click"));
  assert.equal(first.hidden, false);
  assert.equal(second.getAttribute("aria-label"), "Show owner password confirmation");
  assert.equal(fields.get("field-0").spellcheck, false);
  assert.equal(fields.get("field-0").autocapitalize, "off");
  assert.equal(fields.get("field-0").autocorrect, false);
  click(first);
  assert.equal(fields.get("field-0").type, "text");
  assert.equal(fields.get("field-1").type, "password");
  assert.equal(first.getAttribute("aria-label"), "Hide owner password");
  assert.equal(first.getAttribute("aria-pressed"), "true");
  click(first);
  assert.equal(fields.get("field-0").type, "password");
  document.hidden = true;
  for (const [target, event] of [[document, "visibilitychange"], [form, "submit"],
      [form, "invalid"], [form, "reset"], [window, "pagehide"], [window, "pageshow"]]) {
    click(first);
    click(second);
    target.dispatchEvent(new Event(event));
    for (const [i, button] of buttons.entries()) {
      const field = fields.get("field-" + i);
      assert.equal(field.type, "password");
      assert.equal(field.value, "fixture " + i);
      assert.equal(button.getAttribute("aria-pressed"), "false");
    }
  }
});

test("a control cannot reveal a password in a different form", () => {
  const field = {type: "password", value: "fixture", form: new EventTarget()};
  const button = Object.assign(new EventTarget(), {
    form: new EventTarget(), hidden: true, getAttribute: () => "service-password",
  });
  const document = {querySelectorAll: () => [button], getElementById: () => field};
  runInNewContext(source, {document});
  button.dispatchEvent(new Event("click"));
  assert.equal(button.hidden, true);
  assert.equal(field.type, "password");
});

test("reopening domain details leaves the secret hidden and the value intact", () => {
  const form = new EventTarget();
  const details = Object.assign(new EventTarget(), {open: true});
  const field = {form, type: "password", value: "fixture", closest: () => details};
  const attrs = {"aria-controls": "dns-secret"};
  const button = Object.assign(new EventTarget(), {
    form, dataset: {reveal: "domain key secret"},
    getAttribute: key => attrs[key], setAttribute: (key, value) => {attrs[key] = value;},
  });
  const document = Object.assign(new EventTarget(), {
    querySelectorAll: () => [button], getElementById: () => field,
  });
  runInNewContext(source, {document, window: new EventTarget()});
  button.dispatchEvent(new Event("click"));
  assert.equal(field.type, "text");
  details.open = false;
  details.dispatchEvent(new Event("toggle"));
  details.open = true;
  details.dispatchEvent(new Event("toggle"));
  assert.equal(field.type, "password");
  assert.equal(field.value, "fixture");
  assert.equal(attrs["aria-label"], "Show domain key secret");
  assert.equal(attrs["aria-pressed"], "false");
});
