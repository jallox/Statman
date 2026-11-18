package checkers

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
)

var icmpSchema = json.RawMessage(`{
  "type":"object",
  "title":"ICMP check",
  "description":"Sends ICMP echo requests to a host.",
  "properties":{
    "host":{"type":"string","title":"Host"},
    "count":{"type":"integer","minimum":1,"maximum":10,"default":1,"title":"Packets"},
    "privileged":{"type":"boolean","default":false,"title":"Use raw ICMP socket"}
  },
  "required":["host"],
  "additionalProperties":false
}`)

type icmpConfig struct {
	Host       string `json:"host"`
	Count      int    `json:"count"`
	Privileged bool   `json:"privileged"`
}

// ICMPChecker checks host reachability using ICMP echo requests.
type ICMPChecker struct {
	resolver HostResolver
}

// NewICMPChecker creates an ICMP checker using the system resolver.
func NewICMPChecker() *ICMPChecker {
	return &ICMPChecker{resolver: net.DefaultResolver}
}

func (c *ICMPChecker) Type() string { return "icmp" }

func (c *ICMPChecker) DisplayName() string { return "ICMP" }

func (c *ICMPChecker) Description() string { return "Sends ICMP echo requests to a host." }

func (c *ICMPChecker) Schema() json.RawMessage { return append(json.RawMessage(nil), icmpSchema...) }

func (c *ICMPChecker) Validate(config json.RawMessage) error {
	if err := validateSchema(c.Schema(), config); err != nil {
		return err
	}
	_, err := parseICMPConfig(config)
	return err
}

func (c *ICMPChecker) Check(ctx context.Context, config json.RawMessage) (Result, error) {
	if err := c.Validate(config); err != nil {
		return Result{}, err
	}
	parsed, err := parseICMPConfig(config)
	if err != nil {
		return Result{}, err
	}
	address, err := c.resolve(ctx, parsed.Host)
	if err != nil {
		return Result{Status: StatusDown, Err: classifyNetworkError(err), Metadata: map[string]any{}}, nil
	}

	connection, protocol, requestType, replyType, destination, err := openICMPConnection(address, parsed.Privileged)
	if err != nil {
		return Result{}, fmt.Errorf("open ICMP socket: %w", err)
	}
	defer connection.Close()

	packetsReceived := 0
	var totalLatency time.Duration
	for sequence := 1; sequence <= parsed.Count; sequence++ {
		if err := ctx.Err(); err != nil {
			break
		}
		message := icmp.Message{
			Type: requestType,
			Code: 0,
			Body: &icmp.Echo{ID: os.Getpid() & 0xffff, Seq: sequence, Data: []byte("statman")},
		}
		payload, marshalErr := message.Marshal(nil)
		if marshalErr != nil {
			return Result{}, fmt.Errorf("marshal ICMP message: %w", marshalErr)
		}
		if err := connection.SetDeadline(deadlineFromContext(ctx)); err != nil {
			return Result{}, fmt.Errorf("set ICMP deadline: %w", err)
		}
		startedAt := time.Now()
		if _, err := connection.WriteTo(payload, destination); err != nil {
			return Result{}, fmt.Errorf("send ICMP echo: %w", err)
		}
		if receiveICMPReply(connection, protocol, replyType, sequence) {
			packetsReceived++
			totalLatency += time.Since(startedAt)
		}
	}

	packetsSent := parsed.Count
	metadata := map[string]any{
		"packets_sent":    packetsSent,
		"packets_recv":    packetsReceived,
		"packet_loss_pct": float64(packetsSent-packetsReceived) * 100 / float64(packetsSent),
		"avg_rtt_ms":      float64(totalLatency) / float64(time.Millisecond) / float64(max(packetsReceived, 1)),
	}
	if packetsReceived != packetsSent {
		return Result{Status: StatusDown, Latency: totalLatency / time.Duration(max(packetsReceived, 1)), Err: "packet_loss", Metadata: metadata}, nil
	}
	return Result{Status: StatusUp, Latency: totalLatency / time.Duration(packetsReceived), Metadata: metadata}, nil
}

func parseICMPConfig(raw json.RawMessage) (icmpConfig, error) {
	var config icmpConfig
	if err := decodeConfig(raw, &config); err != nil {
		return icmpConfig{}, err
	}
	if strings.TrimSpace(config.Host) == "" {
		return icmpConfig{}, fmt.Errorf("host is required")
	}
	if config.Count == 0 {
		config.Count = 1
	}
	if config.Count < 1 || config.Count > 10 {
		return icmpConfig{}, fmt.Errorf("count must be between 1 and 10")
	}
	return config, nil
}

func (c *ICMPChecker) resolve(ctx context.Context, host string) (net.IP, error) {
	if ip := net.ParseIP(host); ip != nil {
		return ip, nil
	}
	resolver := c.resolver
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	addresses, err := resolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	if len(addresses) == 0 {
		return nil, fmt.Errorf("no IP addresses found")
	}
	return addresses[0].IP, nil
}

func openICMPConnection(address net.IP, privileged bool) (*icmp.PacketConn, int, icmp.Type, icmp.Type, net.Addr, error) {
	if address.To4() != nil {
		network := "udp4"
		destination := net.Addr(&net.UDPAddr{IP: address})
		if privileged {
			network = "ip4:icmp"
			destination = &net.IPAddr{IP: address}
		}
		connection, err := icmp.ListenPacket(network, "0.0.0.0")
		return connection, 1, ipv4.ICMPTypeEcho, ipv4.ICMPTypeEchoReply, destination, err
	}
	network := "udp6"
	destination := net.Addr(&net.UDPAddr{IP: address})
	if privileged {
		network = "ip6:ipv6-icmp"
		destination = &net.IPAddr{IP: address}
	}
	connection, err := icmp.ListenPacket(network, "::")
	return connection, 58, ipv6.ICMPTypeEchoRequest, ipv6.ICMPTypeEchoReply, destination, err
}

func receiveICMPReply(connection *icmp.PacketConn, protocol int, replyType icmp.Type, sequence int) bool {
	buffer := make([]byte, 1500)
	for {
		count, _, err := connection.ReadFrom(buffer)
		if err != nil {
			return false
		}
		message, err := icmp.ParseMessage(protocol, buffer[:count])
		if err != nil || message.Type != replyType {
			continue
		}
		echo, ok := message.Body.(*icmp.Echo)
		if ok && echo.Seq == sequence {
			return true
		}
	}
}
