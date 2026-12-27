<p align="center">
  <img src="packaging/baca.svg" width="88" height="88" alt="Baca icon">
</p>

<h1 align="center">Baca</h1>
<p align="center">Documents and books, without getting in the way.</p>
<p align="center">Native desktop reader · Go · Linux</p>

Baca is the offline reading app in Rumpun Suite. It uses MyGo for its native interface, PdfCraft and WordCraft for document processing, and local readers for EPUB and CBZ. No Electron, WebView or account is required.

The dev8 preview retains the dev7 performance work: bounded background work, virtualized library and reading lists, and local state writes that do not block the UI. Its reader toolbar also adapts to narrow windows without hiding actions. See the [performance measurements and resource bounds](docs/PERFORMANCE.md).

## Read your way

- **Documents:** PDF, DOCX, DOC, ODT, RTF, HTML, Markdown, TXT and TEX.
- **Books and comics:** EPUB and CBZ, with continuous reading by default or single-page navigation.
- **Make a note:** select and copy PDF text, bookmark a passage, highlight a selection, and export an annotated copy while preserving the original.
- **Stay organized:** Explorer folders, right-click file actions, reorderable tabs, recent documents, outline and saved reading positions.
- **Find your place:** command palette, passage search, page navigation, zoom, rotation, fit-to-page and fit-to-width.
- **Make it yours:** light and dark themes, optional PDF inversion, canvas colors, UI scaling and reading typography.

## Getting started

Baca is currently a development preview (**0.1.0-dev8**) targeting Debian 13 amd64. There is no public stable release yet.

If you have the preview Debian package:

```sh
sudo apt install ./baca_0.1.0~dev8_amd64.deb
```

To build from this repository, use Go 1.27.5, Python 3, dpkg-deb, Poppler utilities and the native Linux libraries documented in [Debian packaging](packaging/debian.sh).

```sh
python3 packaging/fetch-engines.py
go test ./...
go build ./cmd/baca
bash packaging/debian.sh
```

The package is written to `dist/`. It includes the pinned upstream PdfCraft 0.23.2 and WordCraft 0.22.0 command-line engines and their notices. The fetch script verifies both upstream package checksums.

## Keyboard shortcuts

| Action | Shortcut |
| --- | --- |
| Open file | Ctrl + O |
| Open folder | Ctrl + Shift + O |
| Command palette | Ctrl + K |
| Search passages | Ctrl + F |
| Bookmark selection | Ctrl + B |
| Copy selection | Ctrl + C |
| Close tab / next tab | Ctrl + W / Ctrl + Tab |
| Fullscreen | F11 |

## Source

| Directory | Responsibility |
| --- | --- |
| `cmd/baca` | Application entry point |
| `internal/app` | Native interface, reading sessions, Explorer and preferences |
| `internal/reader` | Format adapters, engine calls, PDF text, annotations and archives |
| `fixtures` | Synthetic regression documents |
| `packaging` | Debian package and engine provisioning |
| `docs` | [Validation and scope](docs/VALIDATION.md), [performance](docs/PERFORMANCE.md) |

### Local-first by design

Documents stay on the computer. Baca saves reading positions and annotations in its local configuration directory; exporting marks creates a separate PDF. Selectable PDF text is word-granular. Scanned pages without an embedded text layer need OCR, which is not included. DRM, password-protected documents, Office editing, arbitrary HTML scripts, remote resources, advanced EPUB CSS/anchors and full indexing of unopened documents are outside the current preview. Complex Office imports can differ from the original layout. Physical GNOME gesture and compositor testing remains pending.

## Built on open-source work

Thanks to [MyGo](https://github.com/egoist/mygo), [PdfCraft](https://github.com/storytold/pdfcraft), [WordCraft](https://github.com/storytold/wordcraft), the [ArtCraft community](https://github.com/storytold), [Poppler](https://poppler.freedesktop.org/), [Lucide](https://lucide.dev) and Onest (OFL). Upstream notices are retained in [licenses/](licenses/) and in the Debian package.

## Rumpun Suite

[Jelajah](https://github.com/ryandaaa/jelajah) · [Nada](https://github.com/ryandaaa/nada) · [Tonton](https://github.com/ryandaaa/tonton) · **Baca**
