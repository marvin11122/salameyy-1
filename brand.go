package main

import "fmt"

const (
	productName  = "SALAMEY OMNI"
	tagline      = "ONE BINARY. ZERO MERCY. ∞ POTENTIAL."
	productLevel = "DeepMind-style search × Rockstar shipping × hard sandboxing × memetic energy"
)

const asciiLogo = `   ███████  █████  ██       █████  ███    ███ ███████ ██    ██
   ██      ██   ██ ██      ██   ██ ████  ████ ██       ██  ██
   ███████ ███████ ██      ███████ ██ ████ ██ █████     ████
        ██ ██   ██ ██      ██   ██ ██  ██  ██ ██         ██
   ███████ ██   ██ ███████ ██   ██ ██      ██ ███████    ██
                 O M N I  ·  THE MACHINE THAT BUILDS MACHINES`

var slogans = []string{
	"Build bold. Ship clean. Leave no loose ends behind.",
	"Deterministic where it matters, generative where it counts.",
	"Your terminal is the cockpit. The machine is the crew.",
	"Search. Score. Build. Verify. Repeat.",
	"∞ potential is a loop with a good heuristic.",
}

func printAbout() {
	fmt.Println(asciiLogo)
	fmt.Println()
	fmt.Printf("  %s  ·  v%s\n", productName, version)
	fmt.Printf("  %s\n", tagline)
	fmt.Println("  " + productLevel)
	fmt.Println()
	fmt.Println("  Components:")
	fmt.Println("    • OMNI TUI        — charm.land BubbleTea v2 cockpit (dashboard/chat/plan/VM/memory)")
	fmt.Println("    • SALAMEY VM      — own stack machine, assembler, bytecode, disassembler")
	fmt.Println("    • PLAN            — beam search + Monte-Carlo rollouts over fix actions")
	fmt.Println("    • MEMORY          — persistent 64-dim hashed-embedding recall (.salamey/memory.jsonl)")
	fmt.Println("    • SCANNER         — deterministic repo health, secrets, issue markers, duplicates")
	fmt.Println("    • MCP             — stdio JSON-RPC server, 14 tools for coding agents")
	fmt.Println("    • AI              — streaming providers: OpenAI, Anthropic, OpenRouter, local Ollama/LM Studio")
	fmt.Println()
	fmt.Println("  Independent open-source project. Not affiliated with Google/DeepMind, the NSA,")
	fmt.Println("  Microsoft or Apple — only inspired by their engineering standards.")
}
