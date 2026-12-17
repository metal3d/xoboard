package xo

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/metal3d/xoboard/internal/i18n"
	"github.com/mitchellh/go-vnc"
)

// ErrConsoleNeedsToken is returned when the SDK client has no authentication
// token to present to the XO console proxy, which authenticates with the
// session token cookie.
var ErrConsoleNeedsToken = errors.New(i18n.T("the VM console requires an authenticated session token"))

// Console is an RFB session to a Xen Orchestra VM console. It is connected
// through the XO WebSocket-to-TCP proxy at /api/consoles/<vm-id> and exposes
// keyboard and pointer input through Key and Pointer.
type Console struct {
	transport *wsConn
	rfb       *vnc.ClientConn

	ctx       context.Context
	cancel    context.CancelFunc
	done      chan struct{}
	updates   chan struct{}
	closeOnce sync.Once

	// writeMu serializes RFB client messages (frame requests and input) on
	// the WebSocket stream.
	writeMu sync.Mutex

	mu     sync.Mutex
	frame  *image.RGBA
	width  int
	height int
	err    error
}

// OpenConsole connects to the console proxy, performs the RFB handshake and
// starts requesting framebuffer updates. The returned Console must be closed.
func (c *Client) OpenConsole(ctx context.Context, vmID string) (*Console, error) {
	if c.rest == nil || strings.TrimSpace(c.rest.AuthToken.String()) == "" {
		return nil, ErrConsoleNeedsToken
	}
	if strings.TrimSpace(vmID) == "" {
		return nil, errors.New(i18n.T("missing VM identifier"))
	}
	wsURL, origin, err := c.consoleURL(vmID)
	if err != nil {
		return nil, err
	}

	header := http.Header{}
	header.Set("Cookie", "token="+c.rest.AuthToken.String())
	header.Set("Origin", origin)
	tlsConfig := &tls.Config{}
	if c.cfg.Insecure {
		tlsConfig.InsecureSkipVerify = true //nolint:gosec // explicit user choice
	}
	dialer := websocket.Dialer{
		HandshakeTimeout: 20 * time.Second,
		ReadBufferSize:   1 << 20,
		WriteBufferSize:  1 << 20,
		TLSClientConfig:  tlsConfig,
	}
	ws, resp, err := dialer.DialContext(ctx, wsURL.String(), header)
	if err != nil {
		if resp != nil {
			return nil, errors.New(i18n.Tf("console handshake failed: %s", resp.Status))
		}
		return nil, fmt.Errorf("%s: %w", i18n.T("console connection"), err)
	}
	transport := newWSConn(ws)
	// The RFB handshake does not use the dial context, so bound it with a
	// deadline of its own, then clear it for the long-lived frame stream.
	_ = ws.SetReadDeadline(time.Now().Add(20 * time.Second))
	messages := make(chan vnc.ServerMessage, 16)
	rfb, err := vnc.Client(transport, &vnc.ClientConfig{
		Auth:            []vnc.ClientAuth{new(vnc.ClientAuthNone)},
		ServerMessageCh: messages,
	})
	if err != nil {
		_ = ws.Close()
		return nil, fmt.Errorf("%s: %w", i18n.T("VNC handshake"), err)
	}
	_ = ws.SetReadDeadline(time.Time{})

	width := int(rfb.FrameBufferWidth)
	height := int(rfb.FrameBufferHeight)
	if width <= 0 || height <= 0 {
		_ = rfb.Close()
		return nil, errors.New(i18n.T("the console reported an empty framebuffer"))
	}

	// Ask for 32-bit true color with 8-bit components. This keeps the raw
	// encoding conversion simple and avoids a colour map.
	format := vnc.PixelFormat{
		BPP: 32, Depth: 24, BigEndian: false, TrueColor: true,
		RedMax: 255, GreenMax: 255, BlueMax: 255,
		RedShift: 16, GreenShift: 8, BlueShift: 0,
	}
	if err := rfb.SetPixelFormat(&format); err != nil {
		_ = rfb.Close()
		return nil, fmt.Errorf("%s: %w", i18n.T("VNC pixel format"), err)
	}
	// SetPixelFormat does not update the client-side field in go-vnc, but raw
	// decoding uses it. Keep it in sync with what we asked the server to send.
	rfb.PixelFormat = format
	if err := rfb.SetEncodings([]vnc.Encoding{new(vnc.RawEncoding)}); err != nil {
		_ = rfb.Close()
		return nil, fmt.Errorf("%s: %w", i18n.T("VNC encodings"), err)
	}

	frame := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(frame, frame.Bounds(), &image.Uniform{C: color.Black}, image.Point{}, draw.Src)

	// The console lives until Close, independently of the timeout context
	// used for the dial and handshake.
	ctx, cancel := context.WithCancel(context.Background())
	console := &Console{
		transport: transport,
		rfb:       rfb,
		ctx:       ctx,
		cancel:    cancel,
		done:      make(chan struct{}),
		updates:   make(chan struct{}, 1),
		frame:     frame,
		width:     width,
		height:    height,
	}
	if err := console.requestUpdate(false); err != nil {
		_ = rfb.Close()
		cancel()
		return nil, fmt.Errorf("%s: %w", i18n.T("console framebuffer request"), err)
	}
	go console.loop(messages)
	return console, nil
}

func (c *Client) consoleURL(vmID string) (*url.URL, string, error) {
	base := c.rest.BaseURL
	u := *base
	origin := base.Scheme + "://" + base.Host
	switch u.Scheme {
	case "https":
		u.Scheme = "wss"
	case "http":
		u.Scheme = "ws"
	default:
		return nil, "", errors.New(i18n.Tf("unsupported console scheme %q", u.Scheme))
	}
	rootPath := strings.TrimSuffix(strings.TrimSuffix(u.Path, "/"), apiPrefix)
	rootPath = strings.TrimSuffix(rootPath, "/")
	if rootPath == "" {
		rootPath = "/"
	}
	u.Path = path.Join(rootPath, "api/consoles", vmID)
	u.RawQuery = ""
	u.Fragment = ""
	return &u, origin, nil
}

// Size returns the console framebuffer size in pixels.
func (c *Console) Size() (width, height int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.width, c.height
}

// Updates signals that a new frame is available. The channel is closed when
// the console stops.
func (c *Console) Updates() <-chan struct{} {
	return c.updates
}

// Snapshot returns a copy of the latest framebuffer. The copy is safe to hand
// to a Fyne canvas while the console keeps decoding updates.
func (c *Console) Snapshot() *image.RGBA {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.frame == nil {
		return nil
	}
	copyFrame := image.NewRGBA(c.frame.Bounds())
	copy(copyFrame.Pix, c.frame.Pix)
	return copyFrame
}

// Err returns the last console error, if any.
func (c *Console) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

// Close stops the console session. It is safe to call multiple times.
func (c *Console) Close() error {
	c.closeOnce.Do(func() {
		c.cancel()
		_ = c.rfb.Close()
		_ = c.transport.Close()
		<-c.done
	})
	return nil
}

func (c *Console) loop(messages <-chan vnc.ServerMessage) {
	defer close(c.done)
	defer close(c.updates)
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-c.transport.done:
			if c.ctx.Err() == nil {
				c.setErr(errors.New(i18n.T("console connection closed")))
				c.signal()
			}
			return
		case message, ok := <-messages:
			if !ok {
				c.setErr(errors.New(i18n.T("console connection closed")))
				return
			}
			update, ok := message.(*vnc.FramebufferUpdateMessage)
			if !ok {
				continue
			}
			c.apply(update)
			c.signal()
			if err := c.requestUpdate(true); err != nil {
				c.setErr(fmt.Errorf("%s: %w", i18n.T("console update request"), err))
				c.signal()
				return
			}
		}
	}
}

func (c *Console) apply(update *vnc.FramebufferUpdateMessage) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.frame == nil {
		return
	}
	for _, rect := range update.Rectangles {
		raw, ok := rect.Enc.(*vnc.RawEncoding)
		if !ok {
			continue
		}
		for y := range int(rect.Height) {
			row := y * int(rect.Width)
			for x := range int(rect.Width) {
				pixel := raw.Colors[row+x]
				dx := int(rect.X) + x
				dy := int(rect.Y) + y
				if dx < 0 || dy < 0 || dx >= c.width || dy >= c.height {
					continue
				}
				c.frame.SetRGBA(dx, dy, color.RGBA{
					R: uint8(pixel.R),
					G: uint8(pixel.G),
					B: uint8(pixel.B),
					A: 0xFF,
				})
			}
		}
	}
}

func (c *Console) requestUpdate(incremental bool) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return c.rfb.FramebufferUpdateRequest(incremental, 0, 0, uint16(c.width), uint16(c.height))
}

func (c *Console) setErr(err error) {
	c.mu.Lock()
	c.err = err
	c.mu.Unlock()
}

func (c *Console) signal() {
	select {
	case c.updates <- struct{}{}:
	default:
	}
}

var _ net.Conn = (*wsConn)(nil)

// wsConn adapts a WebSocket binary stream to net.Conn, which is what the RFB
// client expects. WebSocket messages may split or join RFB reads, so a reader
// is kept between calls.
type wsConn struct {
	ws        *websocket.Conn
	reader    *bytes.Reader
	writeMu   sync.Mutex
	closeOnce sync.Once
	done      chan struct{}
}

func newWSConn(ws *websocket.Conn) *wsConn {
	return &wsConn{ws: ws, done: make(chan struct{})}
}

func (c *wsConn) Read(p []byte) (int, error) {
	for {
		if c.reader != nil && c.reader.Len() > 0 {
			return c.reader.Read(p)
		}
		messageType, data, err := c.ws.ReadMessage()
		if err != nil {
			c.closeOnce.Do(func() { close(c.done) })
			return 0, err
		}
		if messageType != websocket.BinaryMessage {
			continue
		}
		c.reader = bytes.NewReader(data)
	}
}

func (c *wsConn) Write(p []byte) (int, error) {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if err := c.ws.WriteMessage(websocket.BinaryMessage, p); err != nil {
		c.closeOnce.Do(func() { close(c.done) })
		return 0, err
	}
	return len(p), nil
}

func (c *wsConn) Close() error {
	var err error
	c.closeOnce.Do(func() {
		close(c.done)
		err = c.ws.Close()
	})
	return err
}

func (c *wsConn) LocalAddr() net.Addr  { return c.ws.LocalAddr() }
func (c *wsConn) RemoteAddr() net.Addr { return c.ws.RemoteAddr() }

func (c *wsConn) SetDeadline(t time.Time) error {
	if err := c.ws.SetReadDeadline(t); err != nil {
		return err
	}
	return c.ws.SetWriteDeadline(t)
}

func (c *wsConn) SetReadDeadline(t time.Time) error  { return c.ws.SetReadDeadline(t) }
func (c *wsConn) SetWriteDeadline(t time.Time) error { return c.ws.SetWriteDeadline(t) }
