# Performance and resource bounds

Baca's development preview focuses on responsive reading rather than adding new background services. The performance work keeps the existing native UI, file formats, search behavior, document rendering and local state.

## Measured workloads

These are development measurements from an amd64 cloud computer (AMD EPYC 7763, Go 1.27.5, MyGo 0.11.1, pinned PdfCraft/WordCraft engines). The machine was shared with other build/test work. Ranges are from repeated runs; they are not latency guarantees, device FPS, physical GNOME/Wayland measurements, or peak process RSS. Timings measure the named workload rather than a complete application startup.

| Workload | Before | After |
| --- | ---: | ---: |
| Search about 8 MiB of indexed passage text, no match | 394–664 ms, 36.7 MB allocated per query | 13–25 ms, zero per-query allocations after normalization |
| Submit a large passage-search request to the latest-query worker | matching ran on UI caller | 3–10 µs to enqueue; matching is asynchronous |
| Warm Explorer frame, 2,000 rows | 43–80 ms, ~964 KB/frame | 0.85–1.02 ms, ~9.5 KB/frame |
| Warm Explorer frame, 20,000 rows | previously truncated | 1.08–2.23 ms, ~9.9 KB/frame |
| Submit a cold folder scan | 2,000-file scan took 4.3–5.5 ms on caller | 2.3–12.4 µs to schedule; scan remains asynchronous and took 4.3–7.6 ms in this fixture |
| Rotate a 1,600 × 2,200 RGBA image | 131–159 ms in two runs, one 1,374 ms outlier; 3.52 million allocations | 32–46 ms in the initial repeated runs, two allocations |
| Fresh PDF render and transform | 436–817 ms through PNG transport | 134–204 ms through raw PAM; exact-pixel PNG fallback available |
| Derive PDF rotation/inversion from cached pixels | needed another engine render | 50–54 ms in the PAM-era cached transform benchmark |
| Warm EPUB frame, 1,000-paragraph chapter | 10–13 ms | 1.10–1.81 ms |
| Warm outline frame, 1,000 entries | 24–26 ms, ~109 KB/frame | 1.31–1.83 ms, ~7.35 KB/frame |
| Open and naturally sort 4,000-entry comic archive | 482–1,051 ms, ~33 MB allocated | 39–41 ms, ~3.4 MB allocated |
| Warm command palette, 250 results including blurred backdrop | 138–244 ms, ~9.96 MB/frame | 3.7–6.9 ms, ~19.7 KB/frame |
| Find marks for one page in a 500-mark document | 0.31–0.76 ms, ~130 KB allocated | 28–45 ns, zero allocations with warm page projection |
| Recompute unchanged 1,601-word selection | 0.20–0.38 ms, ~71 KB allocated | 20–35 ns, zero allocations when selection and layer are unchanged |
| Add and remove a mark in a warm 3,000-mark library (single-CPU benchmark) | 19–27 ms, ~1.22 MB allocated | 0.36–0.53 ms, ~102 KB allocated; exact JSON budget unchanged |
| Save caller, synthetic library with 3,000 annotations | 26–47 ms, ~2.8–3.45 MB allocated on caller | 0.21–0.38 ms, ~29–31 KB allocated on caller; one ordered background writer |

The before measurements were run against the pre-change implementation at each stage, starting from 0.1.0-dev6 (commit 04916b9). The current benchmark harness reproduces the workload; some internal setup adapters changed with the implementation. The palette comparison is against the previous uncached backdrop. A pixel comparison of the light and dark palette regression screenshots before/after caching found no changed pixels. The state-writer comparison is caller responsiveness, not a claim that physical disk writes complete faster.

Actual PdfCraft/Poppler integration tests open a 400-page synthetic PDF, then issue 25 rapid page jumps, rotations, inversions and zooms before verifying the exact final raster and word layer. A 12-document burst also verifies that the active tab is not left behind slow background opens. Actual test timing varies sharply with shared VM load. EPUB tests cover 3,000 paragraphs and 60 images, including later images, block-anchor resume, and an outline beyond the old 2,000-row limit. Explorer tests create 6,002 real entries and find the last document.

A ten-minute opt-in six-document soak against the cache/worker checkpoint (b5efb77, before the final annotation-size optimization) completed 2,444 interaction rounds, 2,037 active rasters, 1,630 PDF word layers, 272 inactive palette previews, 144 close/reopen cycles and 118 annotation selections. It verified source PDF byte integrity, state restoration and drained worker queues. Sampled test-process heap/RSS peaked at 101/259 MiB and the retained base-pixel cache at 19.66 million pixels; those samples exclude child-engine RSS and physical GPU/compositor behavior.

## Bounds and trade-offs

- Two document workers across all tabs, with one admission slot reserved for interactive work. Focus changes cancel stale renders and, if needed, preempt/requeue a demoted open. Actual child processes still observe their time and memory limits. Slow kernel filesystem calls cannot always be interrupted immediately.
- One passage-query CPU worker, one ordered state writer, and one directory scanner, each with bounded outstanding work. The directory scanner batches up to 100,000 raw entries, retains up to 20,000 supported entries per folder, and displays up to 50,000 flattened Explorer rows. Hidden folder caches are released. Search filters the expanded Explorer tree; it is not a recursive index of unopened folders.
- A shared 24-million-base-pixel decoded cache (about 96 MB of RGBA) retains recently viewed pages. The active viewport and selected palette preview may temporarily use up to 48 million base pixels (about 192 MB) to avoid repeated decode/evict loops. Mipmaps, texture uploads, engine process memory, and transient decode buffers are additional, so the base-pixel count is not a total RAM guarantee.
- Virtual rows for Explorer, outline, palette results and EPUB blocks avoid building every off-screen element. Stable keys preserve navigation and selection.
- Documents and annotations remain local. A single atomic state writer coalesces rapid snapshots; graceful shutdown flushes the latest snapshot. Abrupt termination before a pending write finishes is not a guarantee of immediate durability.
- Raw PDF PAM pixels are strictly dimension- and length-checked, with PNG fallback for unsupported or oversized output. Existing pinned engines and source files are unchanged. PDF pages without text still require OCR, which is not included.

## Reproduce

Provision the pinned engines first:

```sh
python3 packaging/fetch-engines.py
go test -count=1 ./...
go vet ./...

go test ./internal/app -run '^$' -bench 'Benchmark(PassageSearch8MiB|LargeSearchRequest|ExplorerLargeFrame|Explorer20000Frame|ColdExplorer|LongEpubChapterFrame|LargeOutlineFrame|Palette250Frame|AnnotationLookup|TextSelectionRepeated|AddRemoveAnnotationLargeLibrary|SaveAnnotatedLibrary)' -benchmem -count=3
go test ./internal/reader -run '^$' -bench 'Benchmark(RotateRGBA2200|PDFVariant|ComicArchiveOrder|ChapterParse)' -benchmem -count=3
```

Targeted race testing (Go with CGO and a C compiler):

```sh
CGO_ENABLED=1 go test -race ./internal/app -run 'Test(DocumentQueue|AsyncRapidTab|EpubAsyncImageJobs|PassageSearch|StateWriter|StateSnapshot|ExplorerAsync|ExplorerScannerQueue|CacheKeeps|CacheEviction)' -count=1
```

For an opt-in sustained real-engine, six-document stress run:

```sh
BACA_SOAK_SECONDS=600 go test ./internal/app -run '^TestDocumentSoak$' -count=1 -v -timeout=15m
# Stress the compact toolbar at high UI scale and dark theme:
BACA_SOAK_SECONDS=600 BACA_SOAK_UI_SCALE=150 BACA_SOAK_DEVICE_SCALE=1.25 BACA_SOAK_DARK=1 go test ./internal/app -run '^TestDocumentSoak$' -count=1 -v -timeout=15m
```

A full native off-screen screenshot suite can run with `BACA_SCREENSHOTS=1` after creating `.build/screens`. See [VALIDATION.md](VALIDATION.md) for physical-device limitations.
