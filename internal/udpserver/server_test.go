package udpserver

import (
	"net"
	"testing"
	"time"
)

const (
	testAddress     = ":5002"
	readTimeout     = 5 * time.Second
	emptyDataPacket = "{\"data\":{}}"
)

func TestUDPServer(t *testing.T) {
	go StartServer(testAddress)
	time.Sleep(1 * time.Second)

	conn, err := net.Dial("udp", testAddress)
	if err != nil {
		t.Fatalf("Failed to connect to server: %v", err)
	}
	defer conn.Close()

	message := []byte(emptyDataPacket)
	conn.SetReadDeadline(time.Now().Add(readTimeout))
	_, err = conn.Write(message)
	if err != nil {
		t.Fatalf("Failed to send message: %v", err)
	}

	buf := make([]byte, 1024)
	n, err := conn.Read(buf)
	if err != nil {
		t.Fatalf("Failed to read response: %v", err)
	}
	expected := "Message received"
	if string(buf[:n]) != string(expected) {
		t.Fatalf("Unexpected response: got %v, want %v", string(buf[:n]), expected)
	}
}
