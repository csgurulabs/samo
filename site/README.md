# Samo installation page

Static deploy-ready page for `samo.techguru.uz`.

## Preview

```sh
python3 -m http.server 4173 --directory site
```

Open `http://127.0.0.1:4173`.

If the port is already in use, switch to another one:

```sh
python3 -m http.server 4174 --directory site
```

## Deploy

Publish the contents of `site/` to any static host:

- Nginx/Apache static root
- Cloudflare Pages
- Netlify
- Vercel static output
- GitHub Pages

No build step is required.

## Installer

The installation command shown on the page expects `install.sh` to be available
from the site root:

```sh
curl -fsSL https://samo.techguru.uz/install.sh | sh
```

The script installs Samo with Go:

```sh
GOBIN="$HOME/.local/bin" go install github.com/techgurulabs/samo/cmd/samo@latest
```
