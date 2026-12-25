package cmd

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"sync"

	"github.com/gorilla/websocket"
	"github.com/salamey/salamey/internal/shell"
	"github.com/spf13/cobra"
)

//go:embed terminal
var embeddedFiles embed.FS

var terminalCmd = &cobra.Command{
	Use:   "terminal",
	Short: "Start a web-based terminal server",
	Long:  `Start a web-based terminal server that provides a terminal interface in the browser, integrated with Salamey's shell execution.`,
	RunE:  runTerminal,
}

func init() {
	terminalCmd.Flags().Int("port", 8081, "Port to listen on")
	terminalCmd.Flags().String("host", "localhost", "Host to bind to")
}

func runTerminal(cmd *cobra.Command, args []string) error {
	port, _ := cmd.Flags().GetInt("port")
	host, _ := cmd.Flags().GetString("host")

	// Setup embedded file server
	sub, err := fs.Sub(embeddedFiles, "terminal")
	if err != nil {
		return err
	}
	fileServer := http.FileServer(http.FS(sub))

	// WebSocket upgrader
	upgrader := websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool {
			// Allow all origins for local development
			return true
		},
	}

	mux := http.NewServeMux()
	mux.Handle("/", fileServer)
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		handleWebSocket(w, r, upgrader)
	})

	addr := host + ":" + fmt.Sprintf("%d", port)
	slog.Info("Starting Salamey Terminal server", "address", addr)
	return http.ListenAndServe(addr, mux)
}

type wsMessage struct {
	Type    string `json:"type"`
	Data    string `json:"data,omitempty"`
	Cols    int    `json:"cols,omitempty"`
	Rows    int    `json:"rows,omitempty"`
	Code    int    `json:"code,omitempty"`
	Enabled bool   `json:"enabled,omitempty"`
}

func handleWebSocket(w http.ResponseWriter, r *http.Request, upgrader websocket.Upgrader) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.Error("WebSocket upgrade failed", "error", err)
		return
	}
	defer conn.Close()

	slog.Info("WebSocket connection established", "remote", r.RemoteAddr)

	// Create a new shell for this connection
	sh := shell.NewShell(&shell.Options{
		WorkingDir: os.Getenv("PWD"),
		Env:        os.Environ(),
	})

	var mu sync.Mutex // protect concurrent writes to conn

	// Helper to send JSON message
	send := func(msg wsMessage) error {
		mu.Lock()
		defer mu.Unlock()
		return conn.WriteJSON(msg)
	}

	// Send welcome message
	send(wsMessage{Type: "output", Data: "Salamey Terminal\r\n"})
	send(wsMessage{Type: "output", Data: "Type commands and press Enter to execute.\r\n\r\n"})
	send(wsMessage{Type: "output", Data: "$ "})

	var inputBuffer string
	sudoMode := false

	for {
		_, message, err := conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure) {
				slog.Error("WebSocket read error", "error", err)
			}
			break
		}

		var msg wsMessage
		if err := json.Unmarshal(message, &msg); err != nil {
			slog.Error("Invalid WebSocket message", "error", err)
			continue
		}

		switch msg.Type {
		case "input":
			// Process input character by character
			for _, ch := range msg.Data {
				switch ch {
				case '\r', '\n': // Enter key
					send(wsMessage{Type: "output", Data: "\r\n"})
					if inputBuffer != "" {
						// Execute command
						executeCommand(sh, inputBuffer, send, sudoMode)
						inputBuffer = ""
						send(wsMessage{Type: "output", Data: "$ "})
					} else {
						send(wsMessage{Type: "output", Data: "$ "})
					}
				case '\u007F': // Backspace
					if len(inputBuffer) > 0 {
						inputBuffer = inputBuffer[:len(inputBuffer)-1]
						// Move cursor back, clear character, move cursor back again
						send(wsMessage{Type: "output", Data: "\b \b"})
					}
				case '\u0003': // Ctrl+C
					send(wsMessage{Type: "output", Data: "^C\r\n"})
					inputBuffer = ""
					send(wsMessage{Type: "output", Data: "$ "})
				default:
					if ch >= 32 { // Printable characters
						inputBuffer += string(ch)
						send(wsMessage{Type: "output", Data: string(ch)})
					}
				}
			}
		case "sudo":
			sudoMode = msg.Enabled
			if sudoMode {
				send(wsMessage{Type: "output", Data: "\x1b[33mRoot mode enabled. Commands will be prefixed with sudo.\x1b[0m\r\n"})
			} else {
				send(wsMessage{Type: "output", Data: "\x1b[33mRoot mode disabled.\x1b[0m\r\n"})
			}
		case "resize":
			// Terminal resize - we don't need to do anything for now
			// but we could adjust command output wrapping
		}
	}
}

func executeCommand(sh *shell.Shell, command string, send func(wsMessage) error, sudoMode bool) {
	ctx := context.Background()
	if sudoMode {
		command = "sudo " + command
	}
	stdout, stderr, err := sh.Exec(ctx, command)
	if err != nil {
		exitCode := shell.ExitCode(err)
		if stderr != "" {
			send(wsMessage{Type: "output", Data: "\x1b[31m" + stderr + "\x1b[0m"})
		}
		send(wsMessage{Type: "error", Data: err.Error()})
		send(wsMessage{Type: "exit", Code: exitCode})
	} else {
		if stdout != "" {
			send(wsMessage{Type: "output", Data: stdout})
		}
	}
	send(wsMessage{Type: "output", Data: "\r\n"})
}
