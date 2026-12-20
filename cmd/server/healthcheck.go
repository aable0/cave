package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"
)

// healthcheckCommand is the argument that turns the binary into its own
// container health probe: `cave healthcheck`. The image is built FROM
// scratch, so there is no shell, curl or wget to do it.
const healthcheckCommand = "healthcheck"

// healthcheckPort returns the port the server listens on, from PORT. It
// mirrors the default in internal/config without validating the rest of the
// environment: the probe must not need APP_PASSWORD or SESSION_SECRET.
func healthcheckPort(getenv func(string) string) (int, error) {
	raw := getenv("PORT")
	if raw == "" {
		return 8080, nil
	}
	port, err := strconv.Atoi(raw)
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("PORT %q is not a valid port", raw)
	}
	return port, nil
}

// runHealthcheck asks the server on this machine for /api/health and returns
// nil only for a 200.
func runHealthcheck(ctx context.Context, port int) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	url := "http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(port)) + "/api/health"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health endpoint answered %s", resp.Status)
	}
	return nil
}

// healthcheck is the whole `cave healthcheck` command.
func healthcheck() error {
	port, err := healthcheckPort(os.Getenv)
	if err != nil {
		return err
	}
	return runHealthcheck(context.Background(), port)
}
