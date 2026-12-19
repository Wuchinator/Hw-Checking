// Command agent is the Windows helper: double-click it, and it collects the
// hardware report, uploads it to the HardCheck server and opens the result.
//
//	GOOS=windows go build -ldflags "-X main.serverURL=https://hardcheck.example.com" -o hardcheck-agent.exe ./cmd/agent
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"

	"github.com/hardcheck-dev/hardcheck/internal/agent"
)

// serverURL is baked in at build time.
var serverURL = "http://localhost:8080"

func main() { os.Exit(run()) }

func run() int {
	server := flag.String("server", serverURL, "HardCheck server URL")
	noOpen := flag.Bool("no-open", false, "do not open the report in the browser")
	noWait := flag.Bool("no-wait", false, "do not wait for Enter before exiting")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	a := agent.New(*server, os.Stdout)
	a.NoOpen = *noOpen
	code := 0
	if err := a.Execute(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "Ошибка:", err)
		code = 1
	}
	// Keep the console window open when the exe was started by double-click.
	if !*noWait {
		fmt.Print("\nНажми Enter, чтобы закрыть окно...")
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	}
	return code
}
