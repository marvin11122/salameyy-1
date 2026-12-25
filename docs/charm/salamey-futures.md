# SALAMEY Optional Futures

40 optional build paths for pushing the existing TUI harder with the Charm
stack already present in this repo. These are exploratory directions, not
release promises or unresolved product requirements.

## Bubble Tea / Bubbles Core

1. **Preset Radar**
   Real-time sampling radar with quick jumps between `focused-82`, `escalate-88`, `godzilla`, and custom profiles.

2. **Agent Heat Queue**
   A queue lane that shows which subagent is hot, blocked, idle, or waiting on tools.

3. **Session Reactor**
   A bottom status reactor that pulses when sessions summarize, compact, fork, or import context.

4. **Diff Flight Deck**
   A split diff cockpit for patch preview, staged hunks, and rollback checkpoints.

5. **Provider Pulse**
   A live provider board showing auth, token freshness, model availability, and fallback order.

6. **Context Weigher**
   A panel that scores attached files, docs, AGENTS prompts, and repo context before dispatch.

7. **Prompt Stack Inspector**
   A view that exposes the assembled system prompt, provider prefix, project context, and injected tools.

8. **Tool Budget Meter**
   A lane that tracks bash, view, grep, mcp, and search call density per session.

9. **Compact Memory Forge**
   A compact/summarize surface that previews what context will be retained or crushed.

10. **Interrupt Ladder**
    Priority ladder for queued prompts so the user can demote, cancel, or reroute long-running tasks.

## Glamour / Glow / Markdown Surfaces

11. **Docs Sidecar**
    Keep Charm docs, project docs, and SALAMEY futures open in a persistent markdown sidecar.

12. **Prompt Cookbook**
    Render project-local prompt recipes with Glamour, including variables and example invocations.

13. **Failure Autopsy**
    Turn stack traces, logs, and lint output into browsable markdown incident reports.

14. **Replay Ledger**
    Store notable sessions as rendered markdown timelines with prompts, actions, and outcomes.

15. **Model Cards Lane**
    Rich model cards rendered from Catwalk metadata with reasoning, image, cost, and context traits.

16. **Open Issues Board**
    Surface `open_issues.txt` as a first-class lane, not a forgotten text file.

## Lip Gloss / Ultraviolet / Visual Depth

17. **Theme Forge**
    Multi-palette runtime theme switching with SALAMEY-native colorways instead of legacy defaults.

18. **Signal Bloom**
    Glowing headers and pressure gradients that intensify when agents are thinking or tools are active.

19. **Viewport Storm Map**
    A mini-map showing where major events sit in the conversation history.

20. **Attention Anchors**
    Pins for critical messages, failing tests, or key docs that stay visible while scrolling.

21. **Provider Constellation**
    A constellation-style view of all configured providers and their current reachable models.

22. **Token Weather**
    Weather-like overlays for context pressure, output pressure, and likely summarization thresholds.

## Catwalk / Fantasy / Model Routing

23. **Model Matchmaker**
    Suggest large/small model pairs based on repo size, prompt type, and tool intensity.

24. **Auto Preset Switching**
    Move between precise and expansive sampling presets depending on task class and failure rate.

25. **Inference Ladder**
    Route from cheap scout models to heavy architect models automatically when confidence drops.

26. **Provider Arena**
    Fire the same prompt through multiple providers and compare shape, latency, and tool choices.

27. **Reasoning Escalator**
    Increase `reasoning_effort` after retries or failed patches, then cool it back down when stable.

28. **Image-Capable Mode**
    Detect image-supporting models and unlock screenshot-first debugging flows in the TUI.

## Fang / Cobra / CLI Surface

29. **`salamey presets`**
    CLI command to list, inspect, and apply sampling presets outside the TUI.

30. **`salamey futures`**
    Headless command to print the 40-feature roadmap and filter by library or subsystem.

31. **`salamey doctor --ui`**
    Extended doctor report for themes, dialogs, docs, providers, sessions, and runtime identity.

32. **`salamey replay`**
    Export a session replay bundle for debugging, demos, or regression testing.

## VHS / VCR / Testing

33. **Golden Tapes**
    VHS tapes for onboarding, model switch, sampling preset switch, docs browse, and migrate flow.

34. **UI Regressions Lab**
    Snapshot test critical dialogs so layout drift is caught before release.

35. **Recorded OAuth Drill**
    VCR-backed auth regression tests for provider login and token refresh surfaces.

## Log / Sequin / Freeze / Harmonica

36. **Time-Travel Logs**
    Freeze and replay logs aligned to session events, tool calls, and model changes.

37. **Spring Physics Header**
    Harmonica-based header motion where the interface breathes under tool or token pressure.

38. **Event Stream Sequencer**
    Sequin-style event timeline for prompts, tool calls, diffs, model swaps, and compact actions.

39. **Calm Mode**
    Freeze noisy UI sections temporarily while critical edits or approvals are in progress.

## Wish / Soft Serve / Remote Surfaces

40. **Remote SALAMEY Console**
    Run the TUI over Wish/SSH with session handoff, docs lane, and provider state preserved.
