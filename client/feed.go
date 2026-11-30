package client

import (
	"context"
	"fmt"
	"strings"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	flow "github.com/quantena/flow-go"
)

const maxFeedMessage = 4 << 20

// Feed is a connection to the monitor's live feed.
type Feed struct {
	conn *websocket.Conn
}

// Feed connects to the monitor's feed; ctx bounds the dial only.
func (c *Client) Feed(ctx context.Context) (*Feed, error) {
	if c.cfg.Monitor == "" {
		return nil, errNoURL
	}
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(c.cfg.Monitor, "http")+"/feed", nil)
	if err != nil {
		return nil, fmt.Errorf("dial feed: %w", err)
	}
	conn.SetReadLimit(maxFeedMessage)
	return &Feed{conn: conn}, nil
}

// Subscribe subscribes to the topic of r (its Op is set).
func (f *Feed) Subscribe(ctx context.Context, r flow.Request) error {
	r.Op = "subscribe"
	return wsjson.Write(ctx, f.conn, r)
}

// Unsubscribe unsubscribes from the topic of r (its Op is set).
func (f *Feed) Unsubscribe(ctx context.Context, r flow.Request) error {
	r.Op = "unsubscribe"
	return wsjson.Write(ctx, f.conn, r)
}

// Read returns the next message, in one of the forms of flow.Decode.
func (f *Feed) Read(ctx context.Context) (any, error) {
	_, b, err := f.conn.Read(ctx)
	if err != nil {
		return nil, err
	}
	return flow.Decode(b)
}

// Close closes the connection.
func (f *Feed) Close() error {
	return f.conn.Close(websocket.StatusNormalClosure, "")
}
