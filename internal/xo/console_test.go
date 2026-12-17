package xo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	sdkclient "github.com/vatesfr/xenorchestra-go-sdk/v2/client"
)

func TestConsoleURL(t *testing.T) {
	tests := []struct {
		name       string
		server     string
		wantURL    string
		wantOrigin string
	}{
		{
			name:       "server subpath",
			server:     "https://xo.example.org/xo/",
			wantURL:    "wss://xo.example.org/xo/api/consoles/vm-1",
			wantOrigin: "https://xo.example.org",
		},
		{
			name:       "server root",
			server:     "http://xo.example.org",
			wantURL:    "ws://xo.example.org/api/consoles/vm-1",
			wantOrigin: "http://xo.example.org",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, err := NewClient(Config{Server: tt.server, Token: "t"})
			if err != nil {
				t.Fatal(err)
			}
			u, origin, err := client.consoleURL("vm-1")
			if err != nil {
				t.Fatal(err)
			}
			if got := u.String(); got != tt.wantURL {
				t.Fatalf("url = %q, want %q", got, tt.wantURL)
			}
			if origin != tt.wantOrigin {
				t.Fatalf("origin = %q, want %q", origin, tt.wantOrigin)
			}
		})
	}
}

func TestConsoleNeedsToken(t *testing.T) {
	client := &Client{rest: &sdkclient.Client{}}
	_, err := client.OpenConsole(context.Background(), "vm-1")
	if err != ErrConsoleNeedsToken {
		t.Fatalf("error = %v, want ErrConsoleNeedsToken", err)
	}
}

func TestWSConnReassemblesMessages(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upgrader := websocket.Upgrader{}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("upgrade: %v", err)
			return
		}
		defer conn.Close()
		// The RFB stream is a byte stream even if the server splits it into
		// several WebSocket messages.
		_ = conn.WriteMessage(websocket.BinaryMessage, []byte("abc"))
		_ = conn.WriteMessage(websocket.TextMessage, []byte("ignored"))
		_ = conn.WriteMessage(websocket.BinaryMessage, []byte("def"))
		_, data, err := conn.ReadMessage()
		if err != nil {
			t.Errorf("read echo: %v", err)
			return
		}
		if string(data) != "hello" {
			t.Errorf("echo = %q, want hello", data)
		}
	}))
	defer server.Close()

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	wrapped := newWSConn(conn)
	defer wrapped.Close()

	buffer := make([]byte, 8)
	n, err := wrapped.Read(buffer[:4])
	if err != nil {
		t.Fatal(err)
	}
	if string(buffer[:n]) != "abc" {
		t.Fatalf("first read = %q", buffer[:n])
	}
	n, err = wrapped.Read(buffer[:4])
	if err != nil {
		t.Fatal(err)
	}
	if string(buffer[:n]) != "def" {
		t.Fatalf("second read = %q", buffer[:n])
	}
	if _, err := wrapped.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
}
