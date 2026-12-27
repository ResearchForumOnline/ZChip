// ZChip Code (coding edition).
//
// A CLI shell around Brady's ZMath Code 0.1.8 engine, plus the
// provider-pluggable AI integration layer of ARCHITECTURE.md
// section 3.7 (OpenAI and Meta AI plug-ins; Claude excluded by the
// product owner). Engine operations are the engine's own surfaces,
// invoked on the zmath executable; this binary reimplements none
// of them.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
)

// AppVersion is the release version.
const AppVersion = "0.2.1-dev"

func usage(out io.Writer) {
	fmt.Fprintf(out, `ZChip Code %s (coding edition)

Engine (passed through to the zmath executable):
  zchip-code run FILE.zm [ARG ...]     zmath run
  zchip-code call FILE FN [ARG ...]    zmath call
  zchip-code check FILE                zmath check
  zchip-code bridge                    zmath bridge (JSON lines on stdin)
  zchip-code mcp                       zmath mcp (local MCP server)
  zchip-code q FILE.zq                 simulate a ZMath circuit
  zchip-code zmath [ARG ...]           raw passthrough to zmath

Local GGUF protection (no account or engine required):
  zchip-code gguf --help               protect, check or repair a model

Local quantum research (no account or engine required):
  zchip-code sweep --dir PATH          audit a complete P7 simulation log
  zchip-code phase [--shots N]         plan V14 X and Z readout on a 5° grid
  zchip-code phase --help              filter by payload or analyse counts

AI integration layer (ARCHITECTURE.md section 3.7):
  zchip-code ai providers              list plug-ins and their state
  zchip-code ai ask [--provider NAME] [--model MODEL] "task"
                                       ask a connected assistant to
                                       draft ZMath work on the task
                                       (providers: openai, meta;
                                       claude is excluded by the
                                       product owner)

Configuration:
  zchip-code config path               where the config file lives
  zchip-code config show               show the effective config
                                       (keys are never stored in the
                                       file; each provider names an
                                       environment variable instead)

  zchip-code self-test                 run the built-in checks
  zchip-code version                   print the version
  zchip-code --help                    this text
`, AppVersion)
}

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		usage(os.Stdout)
		return
	}
	if args[0] == "gguf" {
		if err := runGGUF(args[1:], os.Stdout); err != nil {
			fatal(err)
		}
		return
	}
	if args[0] == "sweep" {
		if err := runSweep(args[1:], os.Stdout); err != nil {
			fatal(err)
		}
		return
	}
	if args[0] == "phase" {
		if err := runPhase(args[1:], os.Stdout); err != nil {
			fatal(err)
		}
		return
	}
	cfg, cfgPath, err := LoadConfig()
	if err != nil {
		fatal(err)
	}
	switch args[0] {
	case "version", "--version":
		fmt.Printf("zchip-code %s\n", AppVersion)
	case "--help", "-h", "help":
		usage(os.Stdout)
	case "self-test":
		os.Exit(runSelfTest(DefaultConfig()))
	case "config":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "usage: zchip-code config path|show")
			os.Exit(2)
		}
		switch args[1] {
		case "path":
			fmt.Println(cfgPath)
		case "show":
			fmt.Printf("config file: %s\nzmath_path: %s\n", cfgPath, cfg.ZMathPath)
			reg := NewRegistry(cfg)
			for _, name := range reg.Names() {
				pc := cfg.Providers[name]
				fmt.Printf("provider %s: endpoint=%q model=%q api_key_env=%s\n",
					name, pc.Endpoint, pc.Model, pc.APIKeyEnv)
			}
			fmt.Println("provider claude: EXCLUDED by the product owner (ARCHITECTURE.md section 3.7)")
		default:
			fmt.Fprintln(os.Stderr, "usage: zchip-code config path|show")
			os.Exit(2)
		}
	case "run", "call", "check", "bridge", "mcp", "q":
		code, err := RunZMath(cfg, args...)
		if err != nil {
			fatal(err)
		}
		os.Exit(code)
	case "zmath":
		code, err := RunZMath(cfg, args[1:]...)
		if err != nil {
			fatal(err)
		}
		os.Exit(code)
	case "ai":
		os.Exit(cmdAI(cfg, args[1:]))
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", args[0])
		usage(os.Stderr)
		os.Exit(2)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "zchip-code:", err)
	os.Exit(1)
}

func cmdAI(cfg Config, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: zchip-code ai providers|ask ...")
		return 2
	}
	reg := NewRegistry(cfg)
	switch args[0] {
	case "providers":
		for _, name := range reg.Names() {
			p, _ := reg.Get(name)
			ok, why := p.Configured()
			fmt.Printf("%-8s configured=%v (%s)\n", name, ok, why)
		}
		fmt.Println("claude   EXCLUDED by the product owner (ARCHITECTURE.md section 3.7)")
		return 0
	case "ask":
		provider := "openai"
		model := ""
		var task []string
		rest := args[1:]
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case "--provider":
				if i+1 < len(rest) {
					provider = rest[i+1]
					i++
				}
			case "--model":
				if i+1 < len(rest) {
					model = rest[i+1]
					i++
				}
			default:
				task = append(task, rest[i])
			}
		}
		if len(task) == 0 {
			fmt.Fprintln(os.Stderr, "usage: zchip-code ai ask [--provider NAME] [--model MODEL] \"task\"")
			return 2
		}
		p, err := reg.Get(provider)
		if err != nil {
			fatal(err)
		}
		if model != "" {
			if op, ok := p.(*OpenAIProvider); ok {
				op.cfg.Model = model
			}
		}
		reply, err := p.Complete(context.Background(), zmathSystemPrompt, strings.Join(task, " "))
		if err != nil {
			fatal(err)
		}
		fmt.Println(reply)
		return 0
	default:
		fmt.Fprintln(os.Stderr, "usage: zchip-code ai providers|ask ...")
		return 2
	}
}
