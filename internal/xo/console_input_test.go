package xo

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

type rfbInputEvent struct {
	kind   string
	keysym uint32
	down   bool
	mask   PointerButtons
	x      int
	y      int
}

func newInputServer(t *testing.T, events chan<- rfbInputEvent) *httptest.Server {
	t.Helper()
	upgrader := websocket.Upgrader{}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("upgrade: %v", err)
			return
		}
		stream := newWSConn(conn)
		defer stream.Close()
		if err := serveRFBInput(stream, events); err != nil {
			t.Errorf("RFB mock server: %v", err)
		}
	}))
}

func serveRFBInput(stream *wsConn, events chan<- rfbInputEvent) error {
	if _, err := stream.Write([]byte("RFB 003.008\n")); err != nil {
		return err
	}
	version := make([]byte, 12)
	if _, err := io.ReadFull(stream, version); err != nil {
		return err
	}
	if string(version) != "RFB 003.008\n" {
		return fmt.Errorf("client version = %q", version)
	}
	if _, err := stream.Write([]byte{1, 1}); err != nil { // one security type: None
		return err
	}
	security := make([]byte, 1)
	if _, err := io.ReadFull(stream, security); err != nil {
		return err
	}
	if security[0] != 1 {
		return fmt.Errorf("client security type = %d, want 1", security[0])
	}
	if _, err := stream.Write([]byte{0, 0, 0, 0}); err != nil { // SecurityResult ok
		return err
	}
	shared := make([]byte, 1)
	if _, err := io.ReadFull(stream, shared); err != nil {
		return err
	}
	if err := writeRFBServerInit(stream); err != nil {
		return err
	}

	for {
		var header [1]byte
		if _, err := io.ReadFull(stream, header[:]); err != nil {
			return nil // client closed the stream
		}
		switch header[0] {
		case 0: // SetPixelFormat
			if err := readRFBPayload(stream, 19); err != nil {
				return nil
			}
		case 2: // SetEncodings
			var encHeader [3]byte
			if _, err := io.ReadFull(stream, encHeader[:]); err != nil {
				return nil
			}
			count := binary.BigEndian.Uint16(encHeader[1:])
			if err := readRFBPayload(stream, int(count)*4); err != nil {
				return nil
			}
		case 3: // FramebufferUpdateRequest
			if err := readRFBPayload(stream, 9); err != nil {
				return nil
			}
		case 4: // KeyEvent: down, 2 padding bytes, keysym
			payload := make([]byte, 7)
			if _, err := io.ReadFull(stream, payload); err != nil {
				return nil
			}
			events <- rfbInputEvent{
				kind:   "key",
				down:   payload[0] != 0,
				keysym: binary.BigEndian.Uint32(payload[3:]),
			}
		case 5: // PointerEvent: mask, x, y
			payload := make([]byte, 5)
			if _, err := io.ReadFull(stream, payload); err != nil {
				return nil
			}
			events <- rfbInputEvent{
				kind: "pointer",
				mask: PointerButtons(payload[0]),
				x:    int(binary.BigEndian.Uint16(payload[1:])),
				y:    int(binary.BigEndian.Uint16(payload[3:])),
			}
		default:
			return fmt.Errorf("unexpected client message type %d", header[0])
		}
	}
}

func readRFBPayload(stream *wsConn, size int) error {
	payload := make([]byte, size)
	_, err := io.ReadFull(stream, payload)
	return err
}

func writeRFBServerInit(stream *wsConn) error {
	init := make([]byte, 0, 28)
	init = binary.BigEndian.AppendUint16(init, 640)
	init = binary.BigEndian.AppendUint16(init, 480)
	init = append(init, 32, 24, 0, 1) // 32-bit true colour, little endian
	init = binary.BigEndian.AppendUint16(init, 255)
	init = binary.BigEndian.AppendUint16(init, 255)
	init = binary.BigEndian.AppendUint16(init, 255)
	init = append(init, 16, 8, 0, 0, 0, 0) // shifts and padding
	name := []byte("mock")
	init = binary.BigEndian.AppendUint32(init, uint32(len(name)))
	init = append(init, name...)
	_, err := stream.Write(init)
	return err
}

func TestConsoleKeyAndPointerEvents(t *testing.T) {
	events := make(chan rfbInputEvent, 16)
	server := newInputServer(t, events)
	defer server.Close()

	client, err := NewClient(Config{Server: server.URL, Token: "token"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	console, err := client.OpenConsole(ctx, "vm-1")
	if err != nil {
		t.Fatal(err)
	}
	defer console.Close()

	width, height := console.Size()
	if width != 640 || height != 480 {
		t.Fatalf("size = %dx%d, want 640x480", width, height)
	}
	if err := console.Key(0x61, true); err != nil {
		t.Fatal(err)
	}
	if err := console.Key(0x61, false); err != nil {
		t.Fatal(err)
	}
	if err := console.Pointer(PointerButtonLeft|PointerButtonRight, 123, 456); err != nil {
		t.Fatal(err)
	}
	if err := console.Pointer(0, -10, 999); err != nil {
		t.Fatal(err)
	}

	want := []rfbInputEvent{
		{kind: "key", keysym: 0x61, down: true},
		{kind: "key", keysym: 0x61, down: false},
		{kind: "pointer", mask: PointerButtonLeft | PointerButtonRight, x: 123, y: 456},
		{kind: "pointer", mask: 0, x: 0, y: 479},
	}
	for i, expected := range want {
		select {
		case got := <-events:
			if got != expected {
				t.Fatalf("event %d = %+v, want %+v", i, got, expected)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for event %d", i)
		}
	}
}
