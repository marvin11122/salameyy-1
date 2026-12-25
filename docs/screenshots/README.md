# SALAMEY OMNI — live TUI captures

These are raw PNG captures from the running BubbleTea app in a real xterm
window. They were captured with `import -window <id>` after driving the app
with actual key events; no mock UI, browser rendering, or image retouching.

| Screenshot | View | What is visible |
|---|---|---|
| [dashboard.png](dashboard.png) | Dashboard | Animated block-glyph OMNI face, gradient identity, health and repository cards, prioritized findings, live agent activity |
| [chat.png](chat.png) | Chat | Provider/model, conversation surface and typed prompt (not sent; no API call) |
| [agent.png](agent.png) | Agent | Live deterministic run: scan → plan → grep → VM self-test → summary |
| [plan.png](plan.png) | Planner | Beam-search actions, impact bars, Monte-Carlo verified order |
| [vm.png](vm.png) | VM | `fib(10)=89`, instruction trace, disassembly, registers and stack snapshot |
| [memory.png](memory.png) | Memory | Persistent memory entries, kinds, timestamps and recall hints |
| [models.png](models.png) | Providers | Provider picker, model names, key status and active provider |
| [help.png](help.png) | Help | Keymap, components and CLI reference |

Current captures are **1434 × 840 px**, from a 150 × 44 terminal grid using
DejaVu Sans Mono. The app uses a dark “neon glass” palette, high-contrast
semantic status colors, compact keycaps, rounded cards, an animated face and a
live event feed. xterm runs in `xterm-256color` mode so colored text does not
leak ANSI escape bytes into the screen.

## Re-capture

```bash
scripts/screenshots.sh
scripts/screenshots.sh --no-build
scripts/screenshots.sh --out /tmp/omni-shots --bin /tmp/salamey
```

The script builds a private binary, creates a disposable demo repository with
representative findings and memory, launches xterm, captures all eight views,
checks image size/brightness/differences, then closes the window. It does not
send the sample chat prompt.
