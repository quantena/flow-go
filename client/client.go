// Package client is a Go client of flow: the trading service's commands,
// signed with the trader's key, and the monitor's reads and feed. Deposits
// go on chain, to the vault.
//
// Amounts are in the API's units (see package flow): prices in 0.001 USD,
// quantities in contracts and cash in µUSD.
package client

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	flow "github.com/quantena/flow-go"
	"github.com/quantena/flow-go/sign"
)

const (
	requestTimeout = 30 * time.Second
	maxResponse    = 4 << 20
)

var (
	ErrNoKey = errors.New("no trader key: commands need one")
	errNoURL = errors.New("base url not set")
)

// Config holds the services' base URLs, such as http://localhost:8080.
// A client only needs those of the services it calls.
type Config struct {
	Trading string
	Monitor string
}

// Client calls flow's services. It is safe for concurrent use.
type Client struct {
	cfg  Config
	http *http.Client
	key  *ecdsa.PrivateKey // nil: reads only
	addr common.Address

	mu   sync.Mutex
	info *flow.Info // fetched once
}

// New returns a client of the services at cfg, signing with key, the
// trader's; with a nil key, it only reads.
func New(cfg Config, key *ecdsa.PrivateKey) *Client {
	c := &Client{cfg: cfg, http: &http.Client{Timeout: requestTimeout}, key: key}
	if key != nil {
		c.addr = crypto.PubkeyToAddress(key.PublicKey)
	}
	return c
}

// Address returns the trader's address; zero without a key.
func (c *Client) Address() common.Address {
	return c.addr
}

// APIError is a request a service refused or failed.
type APIError struct {
	Status int
	Msg    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("%d %s: %s", e.Status, http.StatusText(e.Status), e.Msg)
}

// Info returns the trading service's chain, vault, fees and assets; it is
// fetched once.
func (c *Client) Info(ctx context.Context) (flow.Info, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.info != nil {
		return *c.info, nil
	}
	var info flow.Info
	if err := c.call(ctx, http.MethodGet, c.cfg.Trading, "/info", nil, &info); err != nil {
		return flow.Info{}, err
	}
	c.info = &info
	return info, nil
}

// domain returns the signing domain, after checking there is a key.
func (c *Client) domain(ctx context.Context) (sign.Domain, error) {
	if c.key == nil {
		return sign.Domain{}, ErrNoKey
	}
	info, err := c.Info(ctx)
	if err != nil {
		return sign.Domain{}, err
	}
	return sign.NewDomain(info.ChainID), nil
}

// sign signs digest h with the trader's key.
func (c *Client) sign(h common.Hash) ([]byte, error) {
	return sign.Sign(h, c.key)
}

// call sends a request with body, if not nil, as JSON to base+path and
// decodes the answer into out, if not nil.
func (c *Client) call(ctx context.Context, method, base, path string, body, out any) error {
	if base == "" {
		return errNoURL
	}
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, r)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, maxResponse))
	if err != nil {
		return fmt.Errorf("%s %s: read answer: %w", method, path, err)
	}
	if res.StatusCode >= 300 {
		var e flow.ErrorBody
		if json.Unmarshal(b, &e) != nil || e.Error == "" {
			e.Error = string(bytes.TrimSpace(b))
		}
		return &APIError{Status: res.StatusCode, Msg: e.Error}
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(b, out); err != nil {
		return fmt.Errorf("%s %s: decode answer: %w", method, path, err)
	}
	return nil
}
