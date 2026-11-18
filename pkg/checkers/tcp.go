package checkers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

const (
	maxTCPReadBytes       = 64 << 10
	defaultNetworkTimeout = 30 * time.Second
)

var tcpSchema = json.RawMessage(`{
  "type":"object",
  "title":"TCP check",
  "description":"Connects to a TCP service and can exchange a small payload.",
  "properties":{
    "host":{"type":"string","format":"hostname","title":"Host"},
    "port":{"type":"integer","minimum":1,"maximum":65535,"title":"Port"},
    "send":{"type":"string","default":"","title":"Send"},
    "expect":{"type":"string","default":"","title":"Expected response"}
  },
  "required":["host","port"],
  "additionalProperties":false
}`)

type tcpConfig struct {
	Host   string `json:"host"`
	Port   int    `json:"port"`
	Send   string `json:"send"`
	Expect string `json:"expect"`
}

// TCPChecker checks TCP services and optional request/response content.
type TCPChecker struct {
	guard *Guard
}

// NewTCPChecker creates a TCP checker. A nil guard uses the secure default policy.
func NewTCPChecker(guard *Guard) *TCPChecker {
	if guard == nil {
		guard = NewGuard(false)
	}
	return &TCPChecker{guard: guard}
}

func (c *TCPChecker) Type() string { return "tcp" }

func (c *TCPChecker) DisplayName() string { return "TCP" }

func (c *TCPChecker) Description() string { return "Checks a TCP connection and optional response." }

func (c *TCPChecker) Schema() json.RawMessage { return append(json.RawMessage(nil), tcpSchema...) }

func (c *TCPChecker) Validate(config json.RawMessage) error {
	if err := validateSchema(c.Schema(), config); err != nil {
		return err
	}
	_, err := parseTCPConfig(config)
	return err
}

func (c *TCPChecker) Check(ctx context.Context, config json.RawMessage) (Result, error) {
	if err := c.Validate(config); err != nil {
		return Result{}, err
	}
	parsed, err := parseTCPConfig(config)
	if err != nil {
		return Result{}, err
	}
	if err := c.guard.CheckHost(ctx, parsed.Host); err != nil {
		return downResult("blocked_address"), nil
	}

	startedAt := time.Now()
	connection, err := c.guard.dialContext(ctx, "tcp", net.JoinHostPort(parsed.Host, strconv.Itoa(parsed.Port)))
	latency := time.Since(startedAt)
	if err != nil {
		return Result{Status: StatusDown, Latency: latency, Err: classifyNetworkError(err), Metadata: map[string]any{}}, nil
	}
	defer connection.Close()

	deadline := deadlineFromContext(ctx)
	if err := connection.SetDeadline(deadline); err != nil {
		return Result{}, fmt.Errorf("set TCP deadline: %w", err)
	}
	if parsed.Send != "" {
		if _, err := io.WriteString(connection, parsed.Send); err != nil {
			return Result{Status: StatusDown, Latency: time.Since(startedAt), Err: classifyNetworkError(err), Metadata: tcpMetadata(connection)}, nil
		}
	}
	if parsed.Expect == "" {
		return Result{Status: StatusUp, Latency: time.Since(startedAt), Metadata: tcpMetadata(connection)}, nil
	}

	response, err := io.ReadAll(io.LimitReader(connection, maxTCPReadBytes+1))
	if err != nil && !isTimeout(err) && err != io.EOF {
		return Result{Status: StatusDown, Latency: time.Since(startedAt), Err: classifyNetworkError(err), Metadata: tcpMetadata(connection)}, nil
	}
	if isTimeout(err) {
		return Result{Status: StatusDown, Latency: time.Since(startedAt), Err: "timeout", Metadata: tcpMetadata(connection)}, nil
	}
	if len(response) > maxTCPReadBytes || !strings.Contains(string(response), parsed.Expect) {
		return Result{Status: StatusDown, Latency: time.Since(startedAt), Err: "response_mismatch", Metadata: tcpMetadata(connection)}, nil
	}
	return Result{Status: StatusUp, Latency: time.Since(startedAt), Metadata: tcpMetadata(connection)}, nil
}

func parseTCPConfig(raw json.RawMessage) (tcpConfig, error) {
	var config tcpConfig
	if err := decodeConfig(raw, &config); err != nil {
		return tcpConfig{}, err
	}
	if strings.TrimSpace(config.Host) == "" {
		return tcpConfig{}, fmt.Errorf("host is required")
	}
	if config.Port < 1 || config.Port > 65535 {
		return tcpConfig{}, fmt.Errorf("port must be between 1 and 65535")
	}
	return config, nil
}

func tcpMetadata(connection net.Conn) map[string]any {
	return map[string]any{"remote_addr": connection.RemoteAddr().String()}
}

func deadlineFromContext(ctx context.Context) time.Time {
	if deadline, ok := ctx.Deadline(); ok {
		return deadline
	}
	return time.Now().Add(defaultNetworkTimeout)
}

func isTimeout(err error) bool {
	if err == nil {
		return false
	}
	if networkErr, ok := err.(net.Error); ok {
		return networkErr.Timeout()
	}
	return false
}
