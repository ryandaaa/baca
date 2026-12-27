#!/bin/bash
set -euo pipefail
# Exercise the assembled application with bundled engines, not the Go
# test binary or externally configured engine paths.
binary=$(realpath "${1:?usage: packaging/smoke.sh /path/to/baca}")
cd "$(dirname "$0")/.."
unset BACA_PDFCRAFT_CLI BACA_WORDCRAFT_CLI
"$binary" --version
fixtures=(
    "fixtures/Books/Field-guides/Reading the Sky.pdf"
    "fixtures/Documents/River crossings.docx"
    "fixtures/Documents/River crossings.doc"
    "fixtures/Documents/River crossings.odt"
    "fixtures/Documents/Siak.rtf"
    "fixtures/Documents/Siak.html"
    "fixtures/Documents/Siak.md"
    "fixtures/Documents/Notes.txt"
    "fixtures/Documents/Siak.tex"
    "fixtures/Books/Fiction/Last Ferry to Dumai.epub"
    "fixtures/Books/Comics/Sky studies.cbz"
)
for document in "${fixtures[@]}"; do
    "$binary" --verify-file "$document"
done
