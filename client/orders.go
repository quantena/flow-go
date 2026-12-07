package client

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"net/http"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/math"
	flow "github.com/quantena/flow-go"
	"github.com/quantena/flow-go/sign"
)

// Order is an order of the trader's. MaxCost, if not 0, caps what it
// spends (see sign.Order); Qty still caps the contracts.
type Order struct {
	Market   flow.MarketID
	Side     flow.Side
	Price    flow.Tick
	Qty      flow.Qty
	TIF      flow.TIF
	PostOnly bool
	MaxCost  flow.Micros
}

// Place signs o with a random salt and posts it.
func (c *Client) Place(ctx context.Context, o Order) (flow.Placed, error) {
	d, err := c.domain(ctx)
	if err != nil {
		return flow.Placed{}, err
	}
	body, err := c.signOrder(d, o)
	if err != nil {
		return flow.Placed{}, err
	}
	var p flow.Placed
	return p, c.call(ctx, http.MethodPost, c.cfg.Trading, "/orders", body, &p)
}

// signOrder signs o with a random salt.
func (c *Client) signOrder(d sign.Domain, o Order) (flow.PlaceRequest, error) {
	salt, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return flow.PlaceRequest{}, err
	}
	so := sign.Order{
		Trader:   c.addr,
		Market:   uint64(o.Market),
		Side:     uint8(o.Side),
		Price:    uint16(o.Price),
		Qty:      uint64(o.Qty),
		TIF:      uint8(o.TIF),
		PostOnly: o.PostOnly,
		MaxCost:  uint64(o.MaxCost),
		Salt:     (*math.HexOrDecimal256)(salt),
	}
	h, err := d.OrderHash(so)
	if err != nil {
		return flow.PlaceRequest{}, err
	}
	sig, err := c.sign(h)
	if err != nil {
		return flow.PlaceRequest{}, err
	}
	return flow.PlaceRequest{Order: so, Signature: sig}, nil
}

// Batched is the outcome of a batch, in the request's order: for each
// cancel nil or why it failed, and for each order what it did or why it
// failed, as an *APIError.
type Batched struct {
	Cancels []error
	Orders  []Placement
}

// Placement is the outcome of one order of a batch: Placed, or Err.
type Placement struct {
	flow.Placed
	Err error
}

// Batch cancels the trader's orders cancels and then places orders, in one
// step: subscribers see the books with all of it done. Each cancel and
// order succeeds or fails on its own; at most flow.MaxBatch of them.
func (c *Client) Batch(ctx context.Context, cancels []common.Hash, orders []Order) (Batched, error) {
	d, err := c.domain(ctx)
	if err != nil {
		return Batched{}, err
	}
	body := flow.BatchRequest{Cancels: make([]flow.SignedCancel, len(cancels)), Orders: make([]flow.PlaceRequest, len(orders))}
	for i, h := range cancels {
		sig, err := c.sign(d.CancelHash(h))
		if err != nil {
			return Batched{}, err
		}
		body.Cancels[i] = flow.SignedCancel{Order: h, Signature: sig}
	}
	for i, o := range orders {
		if body.Orders[i], err = c.signOrder(d, o); err != nil {
			return Batched{}, err
		}
	}
	var res flow.Batched
	if err := c.call(ctx, http.MethodPost, c.cfg.Trading, "/orders/batch", body, &res); err != nil {
		return Batched{}, err
	}
	if len(res.Cancels) != len(cancels) || len(res.Orders) != len(orders) {
		return Batched{}, fmt.Errorf("batch answered %d cancels and %d orders for %d and %d", len(res.Cancels), len(res.Orders), len(cancels), len(orders))
	}
	b := Batched{Cancels: make([]error, len(cancels)), Orders: make([]Placement, len(orders))}
	for i, r := range res.Cancels {
		b.Cancels[i] = resultErr(r)
	}
	for i, r := range res.Orders {
		if b.Orders[i].Err = resultErr(r); b.Orders[i].Err == nil && r.Placed != nil {
			b.Orders[i].Placed = *r.Placed
		}
	}
	return b, nil
}

// resultErr returns r's error as an *APIError; nil if it succeeded.
func resultErr(r flow.BatchResult) error {
	if r.Status >= 200 && r.Status < 300 {
		return nil
	}
	return &APIError{Status: r.Status, Msg: r.Error}
}

// Cancel cancels the trader's order h.
func (c *Client) Cancel(ctx context.Context, h common.Hash) error {
	d, err := c.domain(ctx)
	if err != nil {
		return err
	}
	sig, err := c.sign(d.CancelHash(h))
	if err != nil {
		return err
	}
	body := flow.CancelRequest{Signature: sig}
	return c.call(ctx, http.MethodPost, c.cfg.Trading, "/orders/"+h.Hex()+"/cancel", body, nil)
}

// CancelAll cancels the trader's resting orders in market m, or in every
// market if m is 0, and returns their hashes. Its timestamp is now, so
// cancels of all must be at least a millisecond apart.
func (c *Client) CancelAll(ctx context.Context, m flow.MarketID) ([]common.Hash, error) {
	d, err := c.domain(ctx)
	if err != nil {
		return nil, err
	}
	ca := sign.CancelAll{Trader: c.addr, Market: uint64(m), Timestamp: uint64(time.Now().UnixMilli())}
	sig, err := c.sign(d.CancelAllHash(ca))
	if err != nil {
		return nil, err
	}
	body := flow.CancelAllRequest{CancelAll: ca, Signature: sig}
	var res flow.Canceled
	return res.Canceled, c.call(ctx, http.MethodPost, c.cfg.Trading, "/orders/cancel-all", body, &res)
}

// Withdraw requests a withdrawal of amount from the trader's account: the
// withdrawal fee is kept from it and the rest paid to the trader's address.
func (c *Client) Withdraw(ctx context.Context, amount flow.Micros) (flow.Withdrawal, error) {
	d, err := c.domain(ctx)
	if err != nil {
		return flow.Withdrawal{}, err
	}
	info, err := c.Info(ctx)
	if err != nil {
		return flow.Withdrawal{}, err
	}
	acct, err := c.Account(ctx, c.addr)
	if err != nil {
		return flow.Withdrawal{}, err
	}
	w := sign.Withdraw{Trader: c.addr, Amount: uint64(amount), Fee: uint64(info.WithdrawalFee), Nonce: acct.WithdrawalNonce}
	sig, err := c.sign(d.WithdrawHash(w))
	if err != nil {
		return flow.Withdrawal{}, err
	}
	body := flow.WithdrawRequest{Withdraw: w, Signature: sig}
	var res flow.Withdrawal
	return res, c.call(ctx, http.MethodPost, c.cfg.Trading, "/withdrawals", body, &res)
}
