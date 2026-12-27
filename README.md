# Baca

A native offline document and ebook reader from Rumpun Suite. Built in Go with MyGo, PdfCraft and WordCraft; no WebView or Electron.

## Reading

- PDF, DOCX, DOC, ODT, RTF, HTML, Markdown, TXT, TEX, EPUB and CBZ.
- Continuous vertical reading by default, single-page mode, document zoom and rotation, fit page/width and chapter navigation.
- Select and copy PDF text, highlight passages and bookmark quotes. Marks survive restarts; export an annotated PDF copy without overwriting the original.
- Dark mode with optional page inversion, canvas palettes, separate UI scale, and reading typography.
- Explorer, reorderable document tabs, recent library, outline, resume position and a command palette with passage search.

## Debian

Install the development preview with `sudo apt install ./baca_0.1.0~dev4_amd64.deb`.
The package bundles only the upstream command-line engines: PdfCraft **0.23.2** and WordCraft **0.22.0**. Poppler utilities provide the selectable word-position layer. Upstream release checksums are pinned in the fetch script.

## Build

Requires Go 1.27.5, Python 3, dpkg-deb, poppler-utils and the native Linux dependencies listed in `packaging/debian.sh`.

```sh
python3 packaging/fetch-engines.py
go test ./...
go build ./cmd/baca
bash packaging/debian.sh
```

## Source layout

- `cmd/baca`: executable entry point
- `internal/app`: native UI, reading sessions, preferences, Explorer, palette and persistence; white-box tests alongside source
- `internal/reader`: format adapters, bounded engine calls, PDF text geometry and annotation export, raster rendering, EPUB/CBZ archive handling
- `internal/app/fonts`, `internal/app/icons`: embedded local assets
- `fixtures`: synthetic documents for regression tests
- `packaging`: reproducible Debian package and upstream engine provisioning
- `docs`: validation and architecture notes

## Scope

Documents remain local. Annotations are stored independently under XDG_CONFIG_HOME/Baca, keyed to the document revision. Export writes a new PDF file. Selection uses the embedded text layer at word granularity; scanned pages require OCR, not currently included. Password-protected PDF/Office, DRM, Office editing, arbitrary HTML scripts and remote resources, advanced EPUB CSS/anchor navigation and full indexing of unopened documents are not supported. Complex Office imports may differ from the source layout. The current preview targets Debian amd64; physical GNOME verification is still pending.

## Credits

- [MyGo](https://github.com/egoist/mygo)
- [PdfCraft](https://github.com/storytold/pdfcraft) and [WordCraft](https://github.com/storytold/wordcraft), from the [ArtCraft community](https://github.com/storytold)
- [Poppler](https://poppler.freedesktop.org/)
- [Lucide](https://lucide.dev) and Onest (OFL)

Bundled upstream notices and licenses are retained in the Debian package.
