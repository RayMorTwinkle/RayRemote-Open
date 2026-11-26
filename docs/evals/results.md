# RayRemote · reproducible results

These measurements apply to the native RayRemote codebase. The standalone public edition has a different signaling service. Its README describes its own verification.

The reference snapshot is `0124b3cc7621`. The working branch started at `6b9b30455889`. Server probes use the candidate at `1f18e4a68987`; frame and picker probes use `ca9df096f024`. The frame checker and picker sources were identical at the snapshot and at the working branch's starting point. The legacy-room change already existed at that starting point.

| Workload | Before | After | Interpretation |
|---|---:|---:|---|
| 16 synthetic previews | 136 | 16 | Metadata ID reads per complete list and update batch |
| 128 previews | 8,256 | 128 | Same operation |
| 512 previews | 131,328 | 512 | All 512 updates applied in both runs |
| Truncated inputs erroneously accepted | 5 / 5 | 0 / 5 | Five fixed prefix/header/payload cuts |
| CLI exit codes matching expectations | 5 / 10 | 10 / 10 | Two valid and eight malformed streams, including the five cuts |
| 128 frames, allocated bytes | 866,911 | 33,441 | B/op, median of five Go benchmark samples |
| 128 frames, allocations | 140 | 15 | allocs/op, same fixture |
| Versioned 768 KiB response, memory sink | 35,968 | 3,200 | B/op, median of seven, one entire response |
| Versioned 768 KiB response, HTTP/1 loopback | 40,909 | 8,264 | B/op, both sides, median of five |
| Empty list request/response via real WebSockets | 5,712 | 5,712 | B/op, both directions through the actual signaling handler |
| Loopback transport recovery fixtures | 5 / 5 | 5 / 5 | Existing invariants, including delivery on a replacement channel |
| Local SQLite pairing fixture | pass | pass | One-time token retrieval, duplicate claim and rebinding controls |

**Timing and counterexamples.** The picker batch median at 16, 128 and 512 windows was respectively 0.0154 → 0.0129, 0.4258 → 1.3384 and 20.5385 → 1.9339 ms. The 128-window case took longer. Static HTTP/1 loopback time increased from 5.097 to 5.594 ms and allocations per request increased from 102 to 107 while total bytes allocated fell. The memory-sink median was 0.185 → 0.371 ms; the list-response round trip was 0.174 → 0.171 ms. These are samples on a shared machine, with synthetic data and sequential runs. They support conclusions about the measured operations. WAN latency, real desktop interaction time, encoding FPS and production tail latency need separate measurements.

The synthetic viewer runs in Node 24.15.0 with rendering stubbed out. The frame checker reads a warmed file with 8 large key access units and 120 smaller delta units. It runs as Go 1.24.3 with a single scheduler thread. The service probes run as Go 1.25.0 on Darwin/arm64, with a single benchmark CPU. The process outputs include the revisions, cases and raw samples.

- [Frame-checker and picker samples](artifacts/frame-picker.log)
- [HTTP contract, pairing and recovery · before](artifacts/http-before.log) · [after](artifacts/http-after.log)
- [Real loopback signaling with a protocol-valid window_list reply · before](artifacts/list-before.log) · [after](artifacts/list-after.log)
- [Initial loopback run, HTTP/1 asset samples · before](artifacts/loopback-initial-before.log) · [after](artifacts/loopback-initial-after.log). Only the BenchmarkLoopbackAsset rows from these files are used. Their early signaling fixture passed a generic echo; the list benchmark above reruns the documented reply on both revisions.

The public copy contains the observations from these private-repository probes. Replaying the pinned native server requires access to those source revisions. The standalone repository can be tested independently.
