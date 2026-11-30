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

// Prices is the monitor's price stream.
type Prices struct {
	body io.ReadCloser
	r    *bufio.Reader
}

// Prices opens the monitor's price stream, until ctx is done or Close.
func (c *Client) Prices(ctx context.Context) (*Prices, error) {
	if c.cfg.Monitor == "" {
		return nil, errNoURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.Monitor+"/prices", nil)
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
		return nil, &APIError{Status: res.StatusCode, Msg: "price stream refused"}
	}
	return &Prices{body: res.Body, r: bufio.NewReader(res.Body)}, nil
}

// Read returns the next price. Events of other kinds are skipped.
func (p *Prices) Read() (flow.PriceEvent, error) {
	var event string
	var data []byte
	for {
		line, err := p.r.ReadBytes('\n')
		if err != nil {
			return flow.PriceEvent{}, err
		}
		line = bytes.TrimRight(line, "\r\n")
		switch {
		case len(line) == 0:
			if event == "price" {
				var e flow.PriceEvent
				if err := json.Unmarshal(data, &e); err != nil {
					return flow.PriceEvent{}, fmt.Errorf("price event: %w", err)
				}
				return e, nil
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

// Close closes the stream.
func (p *Prices) Close() error {
	return p.body.Close()
}
