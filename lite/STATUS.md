# IPED lite: where we stopped

Saved 2026-10-30 (the machine was going to be turned off at 22:00). Full plan:
`C:\Users\osvaldo\.claude\plans\fluffy-yawning-teapot.md` (outside the repo, copy kept in
`lite/PLAN.md`).

Everything is on the local branch `lite` (created from `master`). Nothing was pushed, by decision:
no push, PR or any remote action without an explicit OK.

## Done (commits on `lite`)

1. `e657de77f` profile `lite` (config only), `-profile` help text, `lite/bench/measure-processing.ps1`.
2. `483e0123b` `textCacheMaxMemoryChars` (ParsingTaskConfig), used by `TextCache`; lite uses 1M chars.
3. `9dfcf3358` `HashIndex` (compact hash set) replaces the HashMap in `DuplicateTask`; `ExportFileTask`
   uses 4096 fixed locks chosen from the hash instead of one object per hash.
4. Etapa 2 & 3 memory improvements:
   - `ProcessingQueues`: backpressure when `getTotalQueueSize() >= maxQueueSize` for priority 0 items.
   - `Statistics`: `minMemPerThread` defaults to 150 MB under `lite` profile (or `-Diped.minMemPerThread`).
   - `SleuthkitReader`: primitive `CompactIntArray` replaces `ArrayList<Integer>` for `sleuthIdToId` and `tskParentIds`; clears structures and `idTotrackIDMap` after image read.
   - `UfedXmlReader`: `ParentInfo` replaces `IItem` in `pathToParent`; clears maps on read completion.
   - `ParsingTask`: clears `idToItemMap` in `safeProcess()` finally block.
   - `Bootstrap` & `BootstrapUI`: configurable heap factor (`-Diped.heapFactor`) and max heap MB (`-Diped.maxHeapMB`); adds G1 memory reclamation flags (`MinHeapFreeRatio`, `MaxHeapFreeRatio`, `ReservedCodeCacheSize`, `MaxMetaspaceSize`, `UseStringDeduplication`).
5. Etapa 4 (UI analysis optimizations):
   - `AppGraphAnalytics` & `UICaseDataLoader`: Neo4j embedded graph service starts lazily on demand when the graph tab is opened or used instead of at case load.
   - `TimelineResults`: eliminated 128 MB fixed array allocation (`new int[Short.MAX_VALUE][1024]`), dynamic row sizing and fast array reset.
   - `IPEDMultiSource`: `baseDocCache` converted from static leak to instance field.
6. Etapa 5 (AI Agent MCP Server):
   - Native stdio JSON-RPC MCP server (`iped.engine.mcp.McpServer` and `McpToolHandler`) with 10 tools: `iped_open_case`, `iped_list_cases`, `iped_search` (paginated), `iped_get_item`, `iped_get_text`, `iped_categories`, `iped_bookmarks_list`, `iped_bookmarks_add`, `iped_process`, `iped_process_status`.
   - Complete unit test suite (`McpServerTest`) and live integration verified against processed cases.
7. Later commits: see `git log lite`.

Tests added: `TextCacheTest`, `HashIndexTest`; `DuplicateTaskTest` adapted. Run with
`mvn -o -pl iped-engine test -Dtest=...` using Maven at `C:\tools\apache-maven-3.9.9` and
`JAVA_HOME=C:\Program Files\BellSoft\LibericaJDK-11-Full` (mvn is not on PATH).

## Measurements

See `lite/RESULTS.md`. Short version on a 127 MB UFDR, 16 GB machine: lite profile cut time from
105 s to 43 s and peak private memory from 3.9 GB to 2.0 GB, same 5,822 items. The code changes made
so far do not show on this input.

Bench environment (outside the repo, can be deleted):

- `D:\iped-bench\rel-base`: release with the `master` engine jar; `D:\iped-bench\rel-lite`: release
  with the `lite` engine jar. Both have `profiles\lite`.
- `D:\iped-bench\src-master`: git worktree (detached, `master`) used to build the baseline engine jar.
  Remove with `git worktree remove --force D:\iped-bench\src-master` when done.
- `D:\iped-bench\out-*`: outputs of the runs. They contain derived data of a real case: delete them
  when finished.
- To refresh `rel-lite` after code changes: `mvn -o -q -pl iped-engine package -DskipTests`, then copy
  `iped-engine\target\iped-engine-4.4.0-SNAPSHOT.jar` into `D:\iped-bench\rel-lite\lib\`.

## Last thing started (2026-10-30 21:32)

The user left the choice of the larger input to me, so I started the 4.7 GB `.mbox` (path kept in
`D:\iped-bench\mbox-path.txt`, not printed here because it contains personal addresses) with both
engines at the same time, lite profile, `-Xmx800m`:

- `D:\iped-bench\out-mboxB800` (master engine) and `out-mboxC800` (lite engine), summaries in
  `run-mboxB800.log` and `run-mboxC800.log`, memory curves in `out-mbox*.memory.csv`.
- If the machine was shut down while they ran, those output folders are partial: delete them before
  repeating (the script refuses an existing output folder). Times of the two concurrent runs are not
  comparable with each other, only the memory peaks and whether each one finishes.
- The outputs of the earlier UFDR runs were deleted (numbers are in `RESULTS.md`).

## Open issue found at the end of the session

The `master` engine run alone on the mbox (`-Xmx800m`, lite profile) stopped after 163 s without a
`FileList.csv` (details at the end of `RESULTS.md`). Tomorrow: read `D:\iped-bench\diag-mboxB800c.out` (a rerun
with stdout captured; may be partial if the machine was shut down), then run the `lite` engine alone with
the same command and stdout captured. This is the experiment that decides if the code changes help at tight
heap. Run with `java -jar iped.jar -d <mbox> -o <new out> --nogui -profile lite -Xmx800m` from the release
folder, without `--nologfile`.

Update 21:50: heap dumps (`java_pid*.hprof`, now in `D:\iped-bench\dumps`, delete after use) show that
the 800 MB mbox runs had OutOfMemory errors, even the ones that "finished". So the mbox needs a larger
heap; plan: find the smallest `-Xmx` (1500, 2000 MB) at which each engine finishes with no OOM and the same
item count. Always check for new `java_pid*.hprof` after a run (they are written to the current folder).

Started at 21:48 (outside the measuring script, stdout in `D:\iped-bench\diag-mbox*.out`): `out-mboxB1500` and
`out-mboxC1500` (master and lite engines, `-Xmx1500m`, lite profile, run together) plus the earlier
`out-mboxB800c` (master, 800 MB, alone). If the machine shut down, all three are partial: check for
`FileList.csv` in each, delete partial folders and repeat. Heap dumps of these runs land in
`D:\iped-bench\dumps` (the 1500 runs) or in `D:\IPED` (B800c).

## Next steps (in order)

1. **Better corpus.** The tests so far use one small UFDR. The code changes need many items and big
   texts. Candidates found on the PC: other UFDRs in `D:\entrelobos\...\Relatórios Cellebrite\`
   (up to 19 GB), a 4.7 GB `.mbox` under `F:\entrelobos\...\retencao\`, `D:\IPED-releases\*.zip`.
   No E01/dd image and no PST were found. These are real cases: process read-only, output to
   `D:\iped-bench`, do not print contents.
2. Etapa 3 remaining: `SleuthkitReader` (`ArrayList<Integer>` to int arrays, clear `idTotrackIDMap`),
   `UfedXmlReader` (`pathToParent` holds whole `IItem`s, ZIP byte cache size), `ParsingTask.idToItemMap`
   cleanup, `ProcessingQueues` cap for priority > 0, configurable `ExportFileTask` SQLite cache and
   H2 cache (needs a proper config class first).
3. Etapa 2: JVM flags and heap factor (`Bootstrap.java:70`, `BootstrapUI.java:28`). The measurements
   say about 500 MB per run is outside the heap.
4. Etapa 4 (analysis UI) and Etapa 5 (MCP server `iped-mcp`), Etapa 6 (slim distribution), Etapa 7
   (Rust triage tool): see the plan.

## Facts worth remembering

- Heap per thread rule: the engine refuses to start with less than 200 MB x numThreads
  (`Statistics.java:408-417`).
- `LocalConfig.txt` can be shipped inside a profile (fastmode does it); properties files merge key by
  key over the defaults.
- Do not add Claude/AI attribution to commits, PRs or comments (user rule). Do not push.

## 2026-12-02: PDF digital signatures brought to IPED Lite

The user's own contribution (PDF signature extraction, branch `feature/pdf-signatures-v2`, issue #3016 in
sepinf-inc/IPED) was cherry-picked onto `lite` (commits c86e2fd66 and 230a17166) and wired to the Go Hub:

- `iped.engine.task.SignatureReportTask` writes `Signatures.csv` next to `FileList.csv` (one row per signed PDF and per
  `.p7s` signature subitem). Enabled by `enableSignatureReport = true` in profiles `lite` and `lite-contracts`.
  Not written on `--continue`/`--restart`.
- Profile `lite-contracts` = lite + expansion of "PDF Documents" so every signature is a row (which one is invalid).
  Costs more items/time because images embedded in PDFs are extracted too.
- Hub (`core-go`): table `assinaturas`, import in `ImportarCasoIPED` and in the `iped-lite` module output, timeline events
  (invalid = alta; unknown or content after signature = media), entities (assinante, cpf, cnpj, organizacao, email,
  emissor_certificado, certificado_sha256), MCP tool `iped_signatures_list` (20 tools now). Also fixed the BOM of
  `FileList.csv` that hid the `Name` column.
- Checked end to end with the CC0 corpus (`iped-parsers-impl/src/test/resources/test-files/pdf-signatures`): 13 of 13
  signed PDFs reported with the expected counts, 14 per-signature rows with `lite-contracts`, imported over MCP
  (`D:\iped-bench\iped-hub-test.exe`). Java: 74 signature tests + new tests pass; Go: all packages pass.
- Also cherry-picked from upstream (66 new commits since the merge base; most are the BFAC client): LNK parser streaming
  against OOM (f524a2382, tests 5a2e80cec) and the web API batch endpoint (ba28eaf8b). Not taken: BFAC, OCR config fixes,
  JumpList AppIDs, `#3028` temp file fix. A full merge of `upstream/master` was not tried.
- The signature extractor verifies integrity only (no chain, no revocation, no timestamp authority): reports must say so.
- Open from before: the Oct 31 isolation matrix (`D:\iped-bench\matrix.log`) and the SQLite prototype were never summarized in
  `RESULTS.md`; the ufedlib_py/ForensicsAI notes are in `ALTERNATIVES.md`.

## 2026-12-02: PR #1 of ojaneri/ipedlite (accessibility) merged into lite

PR #1 (author ohackercego, "Acessibilidade completa para leitores de tela", merged on GitHub 2026-12-01 into
`ipedlite/main`, commit 24b3e90c7) was fetched and merged into the local `lite` (no conflicts: it touches the web panel
`core-go/internal/web/static/index.html`, `iped-app/.../ui/A11y.java` and a few Swing screens, plus `ACESSIBILIDADE.md`).
PR #2 of the same repo is still open and was not merged.

The merged Swing code did not compile (the author validated only the Go Hub): `App.java` called a nonexistent
`AccessibleContext.setAccessibleRole(...)` and `ProgressFrame.update()` used `newProgressValue` outside its scope.
Both fixed locally (call removed; `progressBar.getValue()`), `mvn -o -pl iped-app compile` passes. The same bug is still on
GitHub `ipedlite/main`, since nothing was pushed. The web panel has no screen for `iped_signatures_list` yet.

## 2026-12-02: signatures tab in the web panel

- New tab "Assinaturas" (Alt+6) and `GET /api/assinaturas` (status, assinante, documento, cert, nivel, posterior, limit,
  offset). Checked in the browser with the CC0 corpus: 13 documents (2 violated, 1 unverified, 10 confirmed, 3 with
  content after the last signature), 14 individual signatures. Pagination checked only through the API test (corpus
  fits in one page). Not tested with a screen reader.
- Bug fixed from the earlier signature work: status filter `valid` also returned `invalid` (substring match), in the
  Hub and in the MCP tool `iped_signatures_list`.
- Bug fixed from PR #1: the active tab highlight never moved.
- Fixed (older than this tab): the web server now refuses requests whose `Host` is not loopback/localhost (DNS
  rebinding could read the case) and requests with a foreign `Origin` (another site could POST bookmarks into the
  custody chain). A reverse proxy using another host name is refused too.
