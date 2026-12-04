package cmd

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"
)

// exitCommandNotRun is the exit code when the command couldn't be started,
// as a shell reports a command it can't find.
const exitCommandNotRun = 127

// Pinging is retried this many times, a second apart, so a short network
// blip doesn't lose the run's result.
var (
	runPingAttempts = 3
	runPingBackoff  = time.Second
)

var heartbeatsRunCmd = &cobra.Command{
	Use:   "run <uuid|ping URL> -- <command> [args...]",
	Short: "Run a command and report its exit code to a heartbeat",
	Long: `Run a command, then check in with its exit code as the exit_code query
parameter. The command's output goes to your terminal, and uptimyctl exits
with the command's exit code, so a pipeline sees what it would without
uptimyctl.

For a non-zero exit code to fail the run, the heartbeat needs a rule that
checks it: create it with 'heartbeats create --check-exit-code'.

Give the heartbeat's ping URL (see 'heartbeats get') to run without an API
key, e.g. in CI; a uuid looks the ping URL up with your key.

With --step, the check-in completes that step of a heartbeat with steps (give
each step the rule with -f, or create with --check-exit-code), so each stage
of a pipeline (plan, code, test, PR) is one line:

  uptimyctl heartbeats run "$PING_URL" --step code -- claude -p "Fix issue 42"

If the check-in itself fails, uptimyctl says so on stderr and still exits with
the command's exit code.`,
	Args: func(cmd *cobra.Command, args []string) error {
		if cmd.ArgsLenAtDash() != 1 || len(args) < 2 {
			return errors.New("usage: uptimyctl heartbeats run <uuid|ping URL> [--step <key>] -- <command> [args...]")
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		step, _ := cmd.Flags().GetString("step")
		pingURL := args[0]
		if !strings.HasPrefix(pingURL, "https://") && !strings.HasPrefix(pingURL, "http://") {
			pingURL = heartbeatPingURL(getHeartbeat(newHeartbeatsClient(), args[0]))
			if pingURL == "" {
				exitErr(fmt.Errorf("heartbeat has no ping URL"))
			}
		}

		code := runCommand(args[1], args[2:])
		if err := pingExitCode(pingURL, step, code); err != nil {
			fmt.Fprintf(os.Stderr, "uptimyctl: the check-in failed, so this run isn't recorded: %v\n", err)
		}
		exit(code)
	},
}

// runCommand runs name with args on this terminal, forwarding interrupts to
// it, and returns its exit code: 128+signal when a signal killed it, as a
// shell reports it.
func runCommand(name string, args []string) int {
	c := exec.Command(name, args...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)

	if err := c.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "uptimyctl: %v\n", err)
		return exitCommandNotRun
	}
	done := make(chan struct{})
	go func() {
		for {
			select {
			case s := <-signals:
				_ = c.Process.Signal(s)
			case <-done:
				return
			}
		}
	}()
	err := c.Wait()
	close(done)
	return exitCodeOf(c.ProcessState, err)
}

func exitCodeOf(state *os.ProcessState, err error) int {
	if state == nil {
		if err != nil {
			return 1
		}
		return 0
	}
	if ws, ok := state.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return 128 + int(ws.Signal())
	}
	return state.ExitCode()
}

// runPingURL adds the exit code and the step to a ping URL.
func runPingURL(pingURL, step string, code int) (string, error) {
	u, err := url.Parse(pingURL)
	if err != nil {
		return "", fmt.Errorf("invalid ping URL: %w", err)
	}
	q := u.Query()
	q.Set("exit_code", strconv.Itoa(code))
	if step != "" {
		q.Set("stepKey", step)
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func pingExitCode(pingURL, step string, code int) error {
	u, err := runPingURL(pingURL, step, code)
	if err != nil {
		return err
	}
	httpClient := &http.Client{Timeout: 15 * time.Second}
	for attempt := 1; ; attempt++ {
		var resp *http.Response
		resp, err = httpClient.Post(u, "application/json", nil)
		if err == nil {
			_ = resp.Body.Close()
			switch {
			case resp.StatusCode < 300:
				return nil
			case resp.StatusCode < 500:
				// Not a ping URL: retrying won't help.
				return fmt.Errorf("HTTP %d", resp.StatusCode)
			}
			err = fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		if attempt == runPingAttempts {
			return err
		}
		time.Sleep(runPingBackoff)
	}
}

func init() {
	heartbeatsRunCmd.Flags().String("step", "", "The step this command is, for a heartbeat with steps")
	heartbeatsCmd.AddCommand(heartbeatsRunCmd)
}
