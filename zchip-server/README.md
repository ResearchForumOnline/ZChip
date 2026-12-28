# ZChip Server

Server checks configured V14 files on a schedule and exposes status, metrics and routing decisions on the local machine. It runs without a tray, browser or ZMath executable.

The current source build uses a [shared ZMath-generated table](../zmath/mind.zm) to decode signed ZChip Mind weights. It resumes grouped decoding after correcting a word and stops on the first rejected word. The [decoder comparison](../zchip-code/results/mind-decode.md) covers in-memory work. Server still returns all tensors on a successful load.

**New in the source build.** Use [`zchip-server model FILE.gguf`](../zchip-code/GGUF.md) as a single offline step before deployment. It recognises 16 Fit 3 and Muse Q downloads and needs no configuration. An exit code of 3 means the input is damaged and a verified separate copy is available. Use the JSON `Output` field to locate the copy and review it before deployment. No server starts during this operation. The recurring V14 schedule is unchanged.

## Start a local service

Extract [ZChip-Developer-Windows-x64.zip](https://github.com/ResearchForumOnline/ZChip/releases/download/v0.2.0/ZChip-Developer-Windows-x64.zip). In PowerShell, open the extracted `ZChip-Developer` folder and run

```powershell
.\zchip-server.exe self-test
.\zchip-server.exe serve
```

This runs in the foreground. Use Ctrl+C to stop. On Linux x64, give [the standalone binary](https://github.com/ResearchForumOnline/ZChip/releases/download/v0.2.0/zchip-server-linux-amd64) execute permission and run `./zchip-server-linux-amd64 serve`.

The default address is <http://127.0.0.1:38115/api/status>. Only loopback addresses are accepted.

| Request | Result |
| --- | --- |
| `GET /healthz` | Liveness check |
| `GET /api/status` | JSON snapshot including the last scrub |
| `GET /api/metrics` | Prometheus text metrics |
| `GET /api/route?kernel=K&workload=W` | A logged decision and its reason |
| `POST /api/scrub` | Run one scrub cycle immediately |

A positive route requires a valid certificate and a local calibration win for the same kernel, workload and machine class. The caller decides whether to execute the workload.

## Configure file checks

Start with [config.example.json](config.example.json) and pass `serve -config PATH`. The default target list is empty. A cycle runs at startup and then every 900 seconds by default. Set `-data-dir DIR` or `ZCHIP_SERVER_DATA_DIR` to choose where Server stores its logs and local state.

**Scheduled checks can modify files.** Use `vault scan FILE WORDS` first. The scan streams a raw, LSB-first V14 file without writing it. Exit codes are 0 for clean, 3 for recoverable damage and 1 for rejected words or a read error.

Only add raw streams to `scrub_targets`. Each entry needs a `path` and the exact `words` count. An absolute path avoids ambiguity if the working directory changes. For example, a 7-byte stream holds four packed words.

```json
{
  "scrub_targets": [{"path": "C:/data/sample.v14", "words": 4}]
}
```

The scheduler skips rewriting any stream with rejected words. A successful repair retains the original in a sibling `.bak-*` file. Recovery assumes at most two changed bits per word. Use `agent_weights_path` separately for a ZCMIND14 model, which Server checks without rewriting.

[Checksums](../release/manifests/v0.2.0-sha256.txt) · [Licence](../LICENSING.md)
