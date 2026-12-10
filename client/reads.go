package client

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/ethereum/go-ethereum/common"
	flow "github.com/quantena/flow-go"
)

// Range selects a page of a history, latest first: the items before
// Before, a page's Next ("" for the latest), Limit of them (0 for the
// service's default).
type Range struct {
	Before string
	Limit  int
}

func (r Range) query() string {
	q := url.Values{}
	if r.Before != "" {
		q.Set("before", r.Before)
	}
	if r.Limit > 0 {
		q.Set("limit", strconv.Itoa(r.Limit))
	}
	if len(q) == 0 {
		return ""
	}
	return "?" + q.Encode()
}

// Markets returns the listed markets.
func (c *Client) Markets(ctx context.Context) ([]flow.Market, error) {
	var ms []flow.Market
	return ms, c.call(ctx, http.MethodGet, c.cfg.Monitor, "/markets", nil, &ms)
}

// Settled returns a page of the settled markets.
func (c *Client) Settled(ctx context.Context, r Range) (flow.Page[flow.Market], error) {
	var p flow.Page[flow.Market]
	return p, c.call(ctx, http.MethodGet, c.cfg.Monitor, "/markets/settled"+r.query(), nil, &p)
}

// Book returns market m's flow.
func (c *Client) Book(ctx context.Context, m flow.MarketID) (flow.Book, error) {
	var b flow.Book
	return b, c.call(ctx, http.MethodGet, c.cfg.Monitor, "/markets/"+strconv.FormatUint(uint64(m), 10)+"/book", nil, &b)
}

// Account returns the account of a; an *APIError with status 404 if it
// has none.
func (c *Client) Account(ctx context.Context, a common.Address) (flow.Account, error) {
	var acct flow.Account
	return acct, c.call(ctx, http.MethodGet, c.cfg.Monitor, "/accounts/"+a.Hex(), nil, &acct)
}

// Volume returns a's volume since since, of positions that cost at most
// maxPrice a contract.
func (c *Client) Volume(ctx context.Context, a common.Address, since time.Time, maxPrice flow.Tick) (flow.Volume, error) {
	q := url.Values{"since": {since.UTC().Format(time.RFC3339)}, "maxPrice": {strconv.Itoa(int(maxPrice))}}
	var v flow.Volume
	return v, c.call(ctx, http.MethodGet, c.cfg.Monitor, "/accounts/"+a.Hex()+"/volume?"+q.Encode(), nil, &v)
}

// Trades returns a page of a's trades.
func (c *Client) Trades(ctx context.Context, a common.Address, r Range) (flow.Page[flow.Trade], error) {
	return page[flow.Trade](ctx, c, a, "trades", r)
}

// Payouts returns a page of what a's positions were paid at settlement.
func (c *Client) Payouts(ctx context.Context, a common.Address, r Range) (flow.Page[flow.Payout], error) {
	return page[flow.Payout](ctx, c, a, "payouts", r)
}

// Deposits returns a page of a's deposits.
func (c *Client) Deposits(ctx context.Context, a common.Address, r Range) (flow.Page[flow.Deposit], error) {
	return page[flow.Deposit](ctx, c, a, "deposits", r)
}

// Withdrawals returns a page of a's withdrawals, requested and paid.
func (c *Client) Withdrawals(ctx context.Context, a common.Address, r Range) (flow.Page[flow.WithdrawalEvent], error) {
	return page[flow.WithdrawalEvent](ctx, c, a, "withdrawals", r)
}

// Credits returns a page of a's credit events, in a credit deployment:
// grants, expiries, closes with their gains, and withdrawals.
func (c *Client) Credits(ctx context.Context, a common.Address, r Range) (flow.Page[flow.CreditEvent], error) {
	return page[flow.CreditEvent](ctx, c, a, "credits", r)
}

func page[T any](ctx context.Context, c *Client, a common.Address, kind string, r Range) (flow.Page[T], error) {
	var p flow.Page[T]
	return p, c.call(ctx, http.MethodGet, c.cfg.Monitor, "/accounts/"+a.Hex()+"/"+kind+r.query(), nil, &p)
}
