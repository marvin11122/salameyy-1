<p align="center">
  <img src="assets/banner.svg" alt="SALAMEY OMNI banner" width="100%" />
</p>

# ✦ SALAMEY OMNI

**ONE BINARY. ZERO MERCY. ∞ POTENTIAL.**

A single-binary, terminal-native engineering cockpit: live AI chat, a deterministic
repo scanner, its own stack virtual machine, a DeepMind-style search planner,
persistent associative memory and an MCP server for other coding agents —
all built on [charm.land](https://charm.land) (BubbleTea v2 + Lipgloss v2).

> Independent open-source project. Not affiliated with Google/DeepMind, the NSA,
> Microsoft or Apple — only inspired by their engineering standards.

```
   ███████  █████  ██       █████  ███    ███ ███████ ██    ██
   ██      ██   ██ ██      ██   ██ ████  ████ ██       ██  ██
   ███████ ███████ ██      ███████ ██ ████ ██ █████     ████
        ██ ██   ██ ██      ██   ██ ██  ██  ██ ██         ██
   ███████ ██   ██ ███████ ██   ██ ██      ██ ███████    ██
                 O M N I  ·  THE MACHINE THAT BUILDS MACHINES
```

## What's inside

| Module | What it does |
|---|---|
| **OMNI TUI** | BubbleTea v2 cockpit: dashboard, AI chat (streaming), plan, VM, memory, model picker, approval-gated tools — keys `c a p v b m r e ? q` |
| **SCANNER** | Deterministic repo health 0–100: languages, largest files, issue markers (to-do / fix-me / rough-work tags), secret heuristics, duplicate files (SHA-256), git state, Markdown/JSON/HTML export |
| **SALAMEY VM** | Own stack machine: assembler → bytecode (`SVM1`), 1K stack, 64 KiB memory, 8 registers, CALL/RET, syscalls, bounds checks, step limit, disassembler |
| **PLANNER** | Beam search over fix-action orderings + Monte-Carlo rollouts with a value/cost/risk world model (deterministic LCG, reproducible) |
| **MEMORY** | Persistent `.salamey/memory.jsonl` with 64-dim hashed bag-of-words embeddings, cosine similarity, lexical bonus and recency decay — zero dependencies |
| **AI** | Streaming chat against OpenAI, Anthropic, OpenRouter, xAI, DeepSeek, local Ollama/LM Studio or any OpenAI-compatible endpoint |
| **AGENT TOOLS** | `read_file`, `list_dir`, `grep` free; `write_file` and `run_shell` require `y` approval in the TUI; paths sandboxed to the project |
| **MCP SERVER** | stdio JSON-RPC server with 14 tools (scan, health, read/write, grep, shell, tests, diagnostics, VM, plan, memory) for OpenCode/Claude/any MCP client |

### UI preview

The interface includes a live animated OMNI face, responsive cockpit cards,
provider status, a real agent event feed, and dedicated chat/planner/VM/memory
views. [Open the real screenshot gallery](docs/screenshots/README.md).

![SALAMEY OMNI dashboard — real xterm capture](docs/screenshots/dashboard.png)

## Quickstart

```bash
git clone https://github.com/marvin11122/salameyy-1.git
cd salameyy-1
go build -trimpath -ldflags="-s -w" -o salamey .
./salamey about                 # brand + components
./salamey .                     # TUI cockpit
```

AI is optional; the scanner, VM, planner and memory work offline. To enable chat:

```bash
export OPENAI_API_KEY=sk-...            # or ANTHROPIC_API_KEY / OPENROUTER_API_KEY / XAI_API_KEY / DEEPSEEK_API_KEY
# or fully local:
ollama pull llama3.1                    # no key needed, picked up as provider
./salamey ask "explain the planner in this repo" .
```

Any OpenAI-compatible endpoint:

```bash
SALAMEY_BASE_URL=http://localhost:1234/v1 SALAMEY_MODEL=my-model SALAMEY_API_KEY=x ./salamey
```

## CLI

```text
salamey [path]                       open OMNI TUI cockpit
salamey scan [path] [--json]         deterministic repo audit (exit 2 if health < 60)
salamey plan [path]                  beam + Monte-Carlo fix plan
salamey ask "prompt" [path]          one-shot streaming AI answer
salamey memory add "text" [--kind k] persistent memory
salamey memory list                  list memories
salamey memory recall "query" [k]    associative recall
salamey vm run FILE.svm [root]       run SALAMEY VM program
salamey vm compile FILE.svm [out.bc] assemble to bytecode
salamey vm runbc FILE.bc [root]      run bytecode
salamey vm dis FILE.svm|FILE.bc      disassemble
salamey models                       providers + key status
salamey about | version | help
```

### VM demo

```bash
./salamey vm run examples/fib.svm .   # prints 89 (fib(10)), exit=0, steps=184
./salamey vm compile examples/fib.svm /tmp/fib.bc
./salamey vm dis /tmp/fib.bc
./salamey vm runbc /tmp/fib.bc .
```

Instruction set: `PUSH POP DUP SWAP ADD SUB MUL DIV MOD AND OR XOR SHL SHR NEG NOT LOAD STORE LDBYTE STBYTE JMP JZ JNZ JL JGE CALL RET SETR GETR PRINT READFILE SCAN SHELL HALT`.

### TUI keys

| Context | Keys |
|---|---|
| Dashboard | `c` chat · `a` ask AI about findings · `g` agent · `p` plan · `v` VM · `b` memory · `m` models · `r` rescan · `e` export · `j/k` findings · `?` help · `q` quit |
| Chat | `enter` send · `esc` dashboard · `ctrl+u` clear · `ctrl+c` quit |
| Models | `j/k` choose · `enter` activate |
| Tool approval | `y` approve · any other key reject |

## MCP server

The MCP server lives in `mcp/` (same module). Build it next to the main binary:

```bash
go build -trimpath -ldflags="-s -w" -o salamey .
go build -trimpath -ldflags="-s -w" -o salamey-mcp ./mcp
```

Register in OpenCode (`~/.config/opencode/opencode.jsonc`):

```jsonc
{
  "mcp": {
    "servers": {
      "salamey-omni": {
        "type": "local",
        "command": ["/absolute/path/to/salamey-mcp"]
      }
    }
  }
}
```

Tools: `salamey_scan`, `salamey_health_report`, `salamey_list_dir`, `salamey_read_file`, `salamey_grep`, `salamey_write_file`, `salamey_run_shell`, `salamey_run_tests`, `salamey_git_status`, `salamey_diagnostics`, `salamey_vm_run`, `salamey_plan`, `salamey_remember`, `salamey_recall`. All file tools are sandboxed to the given `root`.

## Architecture

```text
main.go        CLI entry, ask, memory, reports
tui.go         BubbleTea/Lipgloss cockpit
views.go       plan / VM / memory views
brand.go       identity, slogans, about
scanner.go     deterministic repo audit
planner.go     beam search over fix actions
planner_mc.go  Monte-Carlo rollout verification
memory.go      persistent 64-dim hashed-embedding memory
vm.go          stack VM + assembler
vm_bc.go       bytecode serializer + disassembler
vm_cli.go      vm subcommands
ai.go          provider presets, streaming SSE client
tools.go       agent tools with sandbox + approval policy
mcp/main.go    MCP stdio server (JSON-RPC)
mcp/memory.go  MCP memory store
examples/      .svm demo programs
assets/        brand artwork
```

## Tests

```bash
go vet ./... && go test ./... && go build -o salamey .
```

## License

MIT — see `LICENSE`.
