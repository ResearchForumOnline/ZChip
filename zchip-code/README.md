# ZChip Code — coding edition (skeleton)

A CLI shell around Brady's ZMath Code 0.1.8 engine (`zmath`),
plus the provider-pluggable AI integration layer of
ARCHITECTURE.md section 3.7.

```
zchip-code run FILE.zm [ARG ...]   # zmath run, stdio attached
zchip-code call FILE FN [ARG ...]  # zmath call
zchip-code check FILE              # zmath check
zchip-code bridge | mcp            # the engine's own surfaces
zchip-code ai providers            # openai (plug-in), meta (stub),
                                   # claude EXCLUDED by the owner
zchip-code ai ask "task"           # ask a connected assistant
zchip-code config show             # effective config (no keys in it)
zchip-code self-test
```

Configuration is a JSON file (see `config.example.json`); API
keys are never stored in it — each provider names an environment
variable (`OPENAI_API_KEY`, `META_AI_API_KEY`) read at call time.

**Status: skeleton.** See `../PACKAGING.md` for what is
functional, stubbed, or awaiting results.

Shafaet Brady Hussain
ORCID · 0009-0003-3420-7544
