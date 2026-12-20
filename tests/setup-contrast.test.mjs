import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {test} from "node:test";

// Check the declared colors. Actual computed styles, zoom, forced colors and
// obscured focus require separate device checks.
const source = path => readFileSync(new URL(path, import.meta.url), "utf8");
const setup = source("../internal/resident/direction-d.css");
const tokens = source("../brand/dist/css/tokens.css");
const [light, dark] = tokens.split("@media (prefers-color-scheme: dark)");
function palette(css) {
  return Object.fromEntries([...css.slice(css.indexOf(":root")).split("}")[0].matchAll(/--oikela-([\w-]+):\s*#([\da-f]{6});/gi)]
    .map(([, name, hex]) => [name, hex]));
}

function luminance(hex) {
  assert.match(hex, /^[a-f0-9]{6}$/i);
  const [r,g,b] = hex.match(/../g).map(pair => {
    const c = parseInt(pair,16)/255;
    return c <= 0.04045 ? c/12.92 : ((c + 0.055)/1.055)**2.4;
  });
  return 0.2126*r + 0.7152*g + 0.0722*b;
}

for (const [theme, colors] of [["light", palette(light)], ["dark", palette(dark)]]) {
  test(theme + " setup control and link contrast", () => {
    for (const [role, minimum] of [["muted",3], ["focus",3], ["link",4.5]]) {
      for (const bg of ["surface","page","alternate"]) {
        const a = luminance(colors[role]), b = luminance(colors[bg]);
        const ratio = (Math.max(a,b)+0.05)/(Math.min(a,b)+0.05);
        assert.ok(ratio >= minimum, theme + " " + role + " on " + bg + " = " + ratio);
      }
    }
  });
}

test("fields and password controls use the checked border and focus tokens", () => {
  for (const selector of [".dd-panel :is(input", ".dd-password button {"]) {
    const rule = setup.slice(setup.indexOf(selector)).split("}")[0];
    assert.match(rule, /border: var\(--oikela-border\) solid var\(--oikela-muted\)/);
  }
  assert.match(setup, /:focus-visible\s*\{[^}]*var\(--oikela-focus\)/);
  assert.match(setup, /a:not\(\.dd-button\)\) \{ color: var\(--oikela-link\)/);
});
