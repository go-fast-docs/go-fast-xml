# Speed

With v0.22.1, on 1,000 XML files of [the comparison of the series](https://github.com/go-fast-docs/go-fast/blob/main/bench/speed-2026-12-26/REPORT.md) (2026-12-26), text alone takes 0.48 s with one worker and 0.11 s with 24; lxml, the elements' text alone, 0.27 s and 0.08 s; Kreuzberg 1.60 s and 0.33 s.

Go's garbage collector can be given more memory for less work with `GOGC` in the environment (or `debug.SetGCPercent` in a program); the library and its command keep Go's default, 100. The 2,000 files of both sets of [the comparison of the series](https://github.com/go-fast-docs/go-fast/blob/main/bench/speed-2026-12-26/REPORT.md) (74 MB), each read from disk and written as Markdown by one process (its wall time and peak memory, the median of 5 runs; measured with v0.22.1, in gofast v0.16.0, on 2026-12-26):

| `GOGC` | One worker | Peak | 24 workers | Peak |
|---|---|---|---|---|
| 100 (default) | 0.92 s | 101 MB | 0.21 s | 433 MB |
| 200 | 0.86 s | 140 MB | 0.19 s | 585 MB |
| 400 | 0.81 s | 156 MB | 0.18 s | 882 MB |

Measured on a Ryzen 9 9900X (a shared machine), Go 1.27.3, one thread (`-cpu 1`), two to three runs each; user CPU (`user-s/op`) is reported by the batch benchmark because wall time is noisy there.

- `BenchmarkBatch` reads the whole Service-Public dev batch (4,194 files, 106 MB, one of 25 MB), one document at a time, the result dropped: `file` through `ExtractFile` with the profile chosen by the root element, 87 to 98 MB/s across runs (1.0 to 1.14 s user CPU, 920 MB allocated and 5.8 million allocations per batch); `bytes` through `ExtractBytes`, each file read into a reused buffer first, 103 to 106 MB/s; `generic` through `ExtractFile` with generic reading, about 75 MB/s; `encodingxml` tokenizes the same files with `encoding/xml`'s `RawToken` (tokens only, no document), about 108 MB/s.
- `BenchmarkServicePublic` reads a fixed list of 200 of those files from memory: about 91 MB/s and 993 allocations per file with the profile, 93 MB/s and 1,272 generically.
- `BenchmarkExtract` reads a synthetic 10 MiB document generically, about 85 MB/s; `BenchmarkEncodingXML` tokenizes the same bytes with `encoding/xml`, about 115 MB/s.
