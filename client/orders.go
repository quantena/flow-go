package client

import (
	"context"
	"crypto/rand"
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
	salt, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return flow.Placed{}, err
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
		return flow.Placed{}, err
	}
	sig, err := c.sign(h)
	if err != nil {
		return flow.Placed{}, err
	}
	body := flow.PlaceRequest{Order: so, Signature: sig}
	var p flow.Placed
	return p, c.call(ctx, http.MethodPost, c.cfg.Trading, "/orders", body, &p)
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
