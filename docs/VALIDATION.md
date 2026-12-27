# Validation

Development preview 0.1.0-dev6 targets Debian 13 amd64, Go 1.27.5 and MyGo 0.11.1.

Regression coverage includes native off-screen UI rendering of 11 formats, keyboard and command palette navigation, page rendering and cache bounds, repeated navigation, state round trips, PDF selection/copy, non-destructive annotation export and source integrity, continuous scroll, pinch events, bidirectional tab insertion feedback, hover-only close controls, Explorer context menus and non-destructive folder management, standalone settings page, left-aligned settings navigation in both themes, rounded interactive surfaces, appearance and scale preferences, responsive layouts, archive traversal and HTML sanitization.

Actual PdfCraft and WordCraft subprocesses are used in the format tests, with bounded outputs and process timeouts. The original files are not overwritten. Annotation exports are written atomically to a new filename.

Physical GNOME touchpad gestures and compositor title-bar colors require device verification; the off-screen renderer tests input and UI, not physical hardware. PDF selection is word-granular within a page. Image-only PDF pages have no selectable text without OCR.
