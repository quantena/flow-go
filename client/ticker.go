package client

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	flow "github.com/quantena/flow-go"
)

// Ticker is the monitor's ticker: the index prices and the markets'
// touches.
type Ticker struct {
	body io.ReadCloser
	r    *bufio.Reader
}

// Ticker opens the monitor's ticker, until ctx is done or Close.
func (c *Client) Ticker(ctx context.Context) (*Ticker, error) {
	if c.cfg.Monitor == "" {
		return nil, errNoURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.Monitor+"/ticker", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "text/event-stream")
	// a stream: no timeout but ctx
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, &APIError{Status: res.StatusCode, Msg: "ticker refused"}
	}
	return &Ticker{body: res.Body, r: bufio.NewReader(res.Body)}, nil
}

// Read returns the next event: a flow.PriceEvent or a flow.TouchEvent.
// Events of other kinds are skipped.
func (t *Ticker) Read() (any, error) {
	var event string
	var data []byte
	for {
		line, err := t.r.ReadBytes('\n')
		if err != nil {
			return nil, err
		}
		line = bytes.TrimRight(line, "\r\n")
		switch {
		case len(line) == 0:
			switch event {
			case "price":
				return decode[flow.PriceEvent](event, data)
			case "touch":
				return decode[flow.TouchEvent](event, data)
			}
			event, data = "", nil
		case bytes.HasPrefix(line, []byte("event:")):
			event = string(bytes.TrimSpace(line[len("event:"):]))
		case bytes.HasPrefix(line, []byte("data:")):
			data = append(data, bytes.TrimPrefix(line[len("data:"):], []byte(" "))...)
		}
		// comments (":…") and other fields are ignored
	}
}

func decode[E any](event string, data []byte) (any, error) {
	var e E
	if err := json.Unmarshal(data, &e); err != nil {
		return nil, fmt.Errorf("%s event: %w", event, err)
	}
	return e, nil
}

// Close closes the stream.
func (t *Ticker) Close() error {
	return t.body.Close()
}
