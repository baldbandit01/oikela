# Oikela public website

Static HTML and CSS, with shared [brand assets](../brand/README.md). The site follows the system light or dark preference and serves local fonts, logo artwork, icons and images. It uses no JavaScript, analytics, cookies, backend or remote runtime assets. Public navigation is local to the site while public links are under review. Capability examples describe the project vision.

## Build and preview

From the repository root using Python 3.10+:

```sh
python3 website/scripts/build.py
python3 website/scripts/serve.py --port 8080
```

Open `http://127.0.0.1:8080/`. The server binds to loopback and applies the Pages headers and custom 404 locally. Stop with Ctrl+C. Rebuild after editing HTML, CSS, images or brand assets. `website/dist/` is disposable generated output. It can be served independently from the Go project and contains no private handoff materials. To test browser behavior with Chromium, install the development-only tools outside production output:

```sh
npm install --prefix /tmp/oikela-site-check --no-save playwright@1.65.1 @axe-core/playwright@4.14.1
/tmp/oikela-site-check/node_modules/.bin/playwright install chromium
NODE_PATH=/tmp/oikela-site-check/node_modules node website/scripts/browser-qa.cjs http://127.0.0.1:8080/ /tmp/oikela-site-screenshots
```

Chromium requires OS browser libraries. The implementation run used local development dependencies and a loopback server. See the [QA record](qa/README.md).

## Cloudflare Pages

Build from a reviewed GitHub checkout and use [Cloudflare Pages Direct Upload](https://developers.cloudflare.com/pages/get-started/direct-upload/). With approval to deploy, upload the website ZIP in the Cloudflare dashboard or run the following command using an authenticated, owner-configured Wrangler CLI and the approved Direct Upload project.

```sh
: "${OIKELA_PAGES_PROJECT:?Set the separately approved Pages project}"
npx wrangler pages deploy website/dist --project-name "$OIKELA_PAGES_PROJECT"
```

For any approved GitHub Actions deployment, build the same directory and pass it to the deploy step. Keep scoped Pages credentials in the authorized runner’s secrets. See [Cloudflare's CI instructions](https://developers.cloudflare.com/pages/how-to/use-direct-upload-with-continuous-integration/).

After approval, set up `oikela.org` as the Pages custom domain. Configure host-level permanent redirects for `oikela.app`, `www.oikela.app` and `www.oikela.org` to HTTPS on `oikela.org`. Preserve paths and query strings. Provision valid HTTPS certificates for each alias before enabling the redirect, including the HSTS-preloaded `.app` hosts. Use a zone-level redirect rule or Bulk Redirects. Pages `_redirects` is for path-level routing. [Pages redirects](https://developers.cloudflare.com/pages/configuration/redirects/).

The [_headers](public/_headers) policy allows local CSS, images and fonts, denies embedding, sets MIME protection and disables unused browser features. Stable asset filenames use a one-day cache lifetime. Live routing, redirects, TLS and header behavior require a post-deployment check. [Pages response headers](https://developers.cloudflare.com/pages/configuration/headers/).

## Package the website

The build directory is the standalone deployable site. To create a site archive for local review from the repository root:

```sh
python3 website/scripts/build.py
output_dir=$(mktemp -d)
(
  cd website/dist
  python3 -m zipfile -c "$output_dir/oikela-site.zip" ./*
)
```

The site archive has `index.html`, `404.html` and `_headers` at its root. Website deployment and [GitHub Releases for Oikela binaries](../docs/releases.md) are separate. The local build carries the upstream font notices. An external handoff also needs the applicable project component notices and terms. Select brand files for their intended use and consult the [component terms](../docs/licensing.md#embedded-artwork-and-generated-copies) before redistributing design references, proof sheets or additional identity assets.
