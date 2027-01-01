package websocketproxy

import (
	"bytes"
	"io"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// Messages have to arrive unchanged and as one message, also those that are forwarded in parts
func TestLongMessages(t *testing.T) {
	for mode, raw := range forwardingModes {
		t.Run(mode, func(t *testing.T) {
			conn := newTimeoutTest(t, Options{RawByteForwarding: raw}, echo)
			for _, size := range []int{0, 1, maxBufferedMessage - 1, maxBufferedMessage, maxBufferedMessage + 1, 5*maxBufferedMessage + 7, 3} {
				message := make([]byte, size)
				for i := range message {
					message[i] = byte(rand.Int())
				}
				if err := conn.WriteMessage(websocket.BinaryMessage, message); err != nil {
					t.Fatal(err)
				}
				msgType, got, err := conn.ReadMessage()
				if err != nil || msgType != websocket.BinaryMessage || !bytes.Equal(got, message) {
					t.Fatalf("size %d: got type %d, %d bytes, %v", size, msgType, len(got), err)
				}
			}
		})
	}
}

// The start of a long message is forwarded before its end is there, so it is not kept in memory.
// If the client goes away then, the backend must not take the part for a message
func TestLongMessageIsNotBuffered(t *testing.T) {
	started, result := make(chan struct{}), make(chan error, 1)
	conn := newTimeoutTest(t, Options{}, func(conn *websocket.Conn) {
		_, reader, err := conn.NextReader()
		if err == nil {
			_, err = io.ReadFull(reader, make([]byte, maxBufferedMessage))
		}
		if err != nil {
			result <- err
			return
		}
		close(started)
		_, err = io.ReadAll(reader)
		result <- err
	})
	writer, err := conn.NextWriter(websocket.BinaryMessage)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write(make([]byte, 2*maxBufferedMessage)); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case err := <-result:
		t.Fatal(err)
	case <-time.After(5 * time.Second):
		t.Fatal("the message is kept until it is complete")
	}
	conn.NetConn().Close()
	select {
	case err := <-result:
		if err == nil {
			t.Error("the backend got a part as a complete message")
		}
	case <-time.After(5 * time.Second):
		t.Error("the backend was not told that the client is gone")
	}
}
