# Website

The rtc2rec documentation site uses [VitePress](https://github.com/vuejs/vitepress).

- Documentation is generated from `README.md` files in the repository root and module directories.
- `.vitepress/config.mjs` contains the site configuration.
- `api.md` integrates the [Scalar](https://github.com/scalar/scalar) API reference into VitePress.
- `api.data.mjs` pre-renders the API reference from the OpenAPI specification.
- **public/** supplies the OpenAPI specification and documentation images. The build also copies the manifest, icons and WebTorrent viewer from **www/** in the repository root.

## Development

Run from the repository root (Node.js 24):

```sh
make npm_install
make website_dev
```

## Build and preview

```sh
make website_build
make website_preview
```

The complete site, including the generated API reference, is written to `website/dist/`.
