package checkers

import (
	"context"
	"encoding/json"
	"net"
	"strconv"
	"testing"
	"time"
)

func TestTCPCheckerSendsAndMatchesResponse(t *testing.T) {
	listener := startTCPServer(t, func(connection net.Conn) {
		buffer := make([]byte, 64)
		count, _ := connection.Read(buffer)
		if string(buffer[:count]) == "PING" {
			_, _ = connection.Write([]byte("PONG"))
		}
	})
	defer listener.Close()

	checker := NewTCPChecker(NewGuard(true))
	result, err := checker.Check(context.Background(), tcpConfigJSON(listener, `,"send":"PING","expect":"PONG"`))
	if err != nil {
		t.Fatalf("Check() error = %v", err)
	}
	if result.Status != StatusUp {
		t.Errorf("result = %#v", result)
	}
	if result.Metadata["remote_addr"] == "" {
		t.Error("result does not include remote_addr")
	}
}

func TestTCPCheckerReportsMismatchTimeoutAndRefusal(t *testing.T) {
	mismatchServer := startTCPServer(t, func(connection net.Conn) {
		_, _ = connection.Write([]byte("NOPE"))
	})
	defer mismatchServer.Close()
	checker := NewTCPChecker(NewGuard(true))
	result, err := checker.Check(context.Background(), tcpConfigJSON(mismatchServer, `,"expect":"PONG"`))
	if err != nil {
		t.Fatalf("mismatch Check() error = %v", err)
	}
	if result.Status != StatusDown || result.Err != "response_mismatch" {
		t.Errorf("mismatch result = %#v", result)
	}

	timeoutServer := startTCPServer(t, func(connection net.Conn) {
		buffer := make([]byte, 1)
		_, _ = connection.Read(buffer)
	})
	defer timeoutServer.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	result, err = checker.Check(ctx, tcpConfigJSON(timeoutServer, `,"expect":"PONG"`))
	if err != nil {
		t.Fatalf("timeout Check() error = %v", err)
	}
	if result.Status != StatusDown || result.Err != "timeout" {
		t.Errorf("timeout result = %#v", result)
	}

	closedListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen closed port: %v", err)
	}
	address := closedListener.Addr().(*net.TCPAddr)
	if err := closedListener.Close(); err != nil {
		t.Fatalf("close listener: %v", err)
	}
	result, err = checker.Check(context.Background(), json.RawMessage(`{"host":"127.0.0.1","port":`+strconv.Itoa(address.Port)+`}`))
	if err != nil {
		t.Fatalf("refusal Check() error = %v", err)
	}
	if result.Status != StatusDown || result.Err != "connection_refused" {
		t.Errorf("refusal result = %#v", result)
	}
}

func TestTCPCheckerRejectsPrivateAddressesByDefault(t *testing.T) {
	checker := NewTCPChecker(nil)
	result, err := checker.Check(context.Background(), json.RawMessage(`{"host":"127.0.0.1","port":1}`))
	if err != nil {
		t.Fatalf("Check() error = %v", err)
	}
	if result.Status != StatusDown || result.Err != "blocked_address" {
		t.Errorf("result = %#v", result)
	}
}

func startTCPServer(t *testing.T, handler func(net.Conn)) net.Listener {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	go func() {
		connection, acceptErr := listener.Accept()
		if acceptErr != nil {
			return
		}
		defer connection.Close()
		handler(connection)
	}()
	return listener
}

func tcpConfigJSON(listener net.Listener, suffix string) json.RawMessage {
	address := listener.Addr().(*net.TCPAddr)
	return json.RawMessage(`{"host":"127.0.0.1","port":` + strconv.Itoa(address.Port) + suffix + `}`)
}
