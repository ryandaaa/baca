# Validation

Development preview 0.1.0-dev8 targets Debian 13 amd64, Go 1.27.5 and MyGo 0.11.1.

Regression coverage includes native off-screen UI rendering of 11 formats, keyboard and command palette navigation, page rendering and cache bounds, repeated navigation, state round trips, PDF selection/copy, non-destructive annotation export and source integrity, continuous scroll, pinch events, bidirectional tab insertion feedback, hover-only close controls, Explorer context menus and non-destructive folder management, standalone settings page, left-aligned settings navigation in both themes, rounded interactive surfaces, appearance and scale preferences, responsive layouts, archive traversal and HTML sanitization.

The dev7 performance work also verifies a 400-page PDF under repeated viewport changes, a 12-tab opening burst, 3,000-paragraph EPUB with 60 images, 6,002 real directory entries, virtualized 20,000-row Explorer, canceled/requeued document opens, inactive palette preview cache protection, bounded asynchronous directory/search/state work, raw-PAM/PNG pixel equality and state durability on graceful close. The performance workloads and reproduction steps are in [PERFORMANCE.md](PERFORMANCE.md).

Dev8 additionally verifies actual rotated PDF drag selection, copy, highlight, bookmark, export, persistence, continuous scroll and pinch at 100–150% UI scale and 1–2× off-screen device scale. At the 720×520 minimum window, the reader toolbar reflows into two rows; every PDF action is reachable at 100%, 125% and 150% scale, including the compact fitted-page layout, and EPUB/CBZ controls remain reachable. Four normal-width screenshot comparisons against dev7 were pixel-identical. Physical GNOME and real touchpad testing remain pending.

The Debian smoke script (`packaging/smoke.sh`) also opens all 11 format families using the assembled binary and bundled engines, without external engine environment overrides.

Actual PdfCraft and WordCraft subprocesses are used in the format tests, with bounded outputs and process timeouts. The original files are not overwritten. Annotation exports are written atomically to a new filename.

Physical GNOME touchpad gestures and compositor title-bar colors require device verification; the off-screen renderer tests input and UI, not physical hardware. PDF selection is word-granular within a page. Image-only PDF pages have no selectable text without OCR.
