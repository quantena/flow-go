package client

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	flow "github.com/quantena/flow-go"
	"github.com/quantena/flow-go/sign"
)

const chainID = 84532

var market = flow.NewMarketID(1, 1_800_000_000)

// fake answers as the trading service and the monitor do, checking that
// every command is signed by trader.
type fake struct {
	t      *testing.T
	trader common.Address
	domain sign.Domain
	infos  atomic.Int32
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	signedBy := func(h common.Hash, sig []byte) {
		if a, err := sign.Signer(h, sig); err != nil || a != f.trader {
			f.t.Errorf("%s: signed by %s, %v", r.URL.Path, a, err)
		}
	}
	reply := func(v any) { json.NewEncoder(w).Encode(v) }
	switch {
	case r.URL.Path == "/info":
		f.infos.Add(1)
		reply(flow.Info{ChainID: chainID, WithdrawalFee: 10_000, Assets: []flow.AssetInfo{{Code: 1, Name: "BTC", Kind: flow.KindPrice, WindowSecs: 300}}})
	case r.URL.Path == "/orders":
		var req flow.PlaceRequest
		json.NewDecoder(r.Body).Decode(&req)
		h, err := f.domain.OrderHash(req.Order)
		if err != nil {
			f.t.Fatal(err)
		}
		signedBy(h, req.Signature)
		o := req.Order
		if o.Trader != f.trader || flow.MarketID(o.Market) != market || flow.Side(o.Side) != flow.Sell || o.Price != 550 || o.Qty != 3 || flow.TIF(o.TIF) != flow.IOC {
			f.t.Errorf("order %+v", o)
		}
		reply(flow.Placed{Hash: h, Filled: 3, Fills: []flow.Lot{{Price: 600, Qty: 3}}})
	case r.URL.Path == "/orders/batch":
		var req flow.BatchRequest
		json.NewDecoder(r.Body).Decode(&req)
		res := flow.Batched{}
		for _, c := range req.Cancels {
			signedBy(f.domain.CancelHash(c.Order), c.Signature)
			res.Cancels = append(res.Cancels, flow.BatchResult{Status: http.StatusNoContent})
		}
		res.Cancels[1] = flow.BatchResult{Status: http.StatusNotFound, Error: "no such order"}
		for _, o := range req.Orders {
			h, err := f.domain.OrderHash(o.Order)
			if err != nil {
				f.t.Fatal(err)
			}
			signedBy(h, o.Signature)
			res.Orders = append(res.Orders, flow.BatchResult{Status: http.StatusOK, Placed: &flow.Placed{Hash: h, Rested: flow.Qty(o.Order.Qty)}})
		}
		reply(res)
	case strings.HasSuffix(r.URL.Path, "/cancel"):
		var req flow.CancelRequest
		json.NewDecoder(r.Body).Decode(&req)
		signedBy(f.domain.CancelHash(common.HexToHash(strings.Split(r.URL.Path, "/")[2])), req.Signature)
	case r.URL.Path == "/orders/cancel-all":
		var req flow.CancelAllRequest
		json.NewDecoder(r.Body).Decode(&req)
		signedBy(f.domain.CancelAllHash(req.CancelAll), req.Signature)
		if req.CancelAll.Market != uint64(market) || req.CancelAll.Timestamp == 0 {
			f.t.Errorf("cancel-all %+v", req.CancelAll)
		}
		reply(flow.Canceled{Canceled: []common.Hash{{1}}})
	case r.URL.Path == "/withdrawals":
		var req flow.WithdrawRequest
		json.NewDecoder(r.Body).Decode(&req)
		signedBy(f.domain.WithdrawHash(req.Withdraw), req.Signature)
		wd := req.Withdraw
		if wd.Amount != 2_000_000 || wd.Fee != 10_000 || wd.Nonce != 4 {
			f.t.Errorf("withdraw %+v", wd)
		}
		reply(flow.Withdrawal{ID: 5, Amount: 2_000_000, Fee: 10_000, Payout: 1_990_000})
	case r.URL.Path == "/accounts/"+f.trader.Hex():
		reply(flow.Account{Address: f.trader, WithdrawalNonce: 4})
	case r.URL.Path == "/accounts/"+f.trader.Hex()+"/credits":
		reply(flow.Page[flow.CreditEvent]{Items: []flow.CreditEvent{{Kind: flow.CreditClosed, Amount: 3, Market: market}}})
	case r.URL.Path == "/accounts/"+f.trader.Hex()+"/trades":
		if r.URL.RawQuery != "before=9.0&limit=2" {
			f.t.Errorf("query %q", r.URL.RawQuery)
		}
		reply(flow.Page[flow.Trade]{Items: []flow.Trade{{Market: market, Qty: 1}}, Next: "8.0"})
	default:
		w.WriteHeader(http.StatusNotFound)
		reply(flow.ErrorBody{Error: "no such thing"})
	}
}

func TestCommands(t *testing.T) {
	k := key(t)
	f := &fake{t: t, trader: crypto.PubkeyToAddress(k.PublicKey), domain: sign.NewDomain(chainID)}
	srv := httptest.NewServer(f)
	defer srv.Close()
	c := New(Config{Trading: srv.URL, Monitor: srv.URL}, k)
	ctx := context.Background()

	p, err := c.Place(ctx, Order{Market: market, Side: flow.Sell, Price: 550, Qty: 3, TIF: flow.IOC})
	if err != nil || p.Filled != 3 || len(p.Fills) != 1 {
		t.Fatalf("place %+v, %v", p, err)
	}
	if err := c.Cancel(ctx, common.Hash{7}); err != nil {
		t.Fatal(err)
	}
	b, err := c.Batch(ctx, []common.Hash{{1}, {2}}, []Order{
		{Market: market, Side: flow.Buy, Price: 480, Qty: 5, TIF: flow.GTC, PostOnly: true},
		{Market: market, Side: flow.Sell, Price: 520, Qty: 4, TIF: flow.GTC, PostOnly: true},
	})
	var batchErr *APIError
	if err != nil || b.Cancels[0] != nil || !errors.As(b.Cancels[1], &batchErr) || batchErr.Status != http.StatusNotFound ||
		b.Orders[0].Err != nil || b.Orders[0].Rested != 5 || b.Orders[1].Rested != 4 || b.Orders[0].Hash == b.Orders[1].Hash {
		t.Fatalf("batch %+v, %v", b, err)
	}
	if hs, err := c.CancelAll(ctx, market); err != nil || len(hs) != 1 {
		t.Fatalf("cancel-all %v, %v", hs, err)
	}
	if wd, err := c.Withdraw(ctx, 2_000_000); err != nil || wd.Payout != 1_990_000 {
		t.Fatalf("withdraw %+v, %v", wd, err)
	}
	if n := f.infos.Load(); n != 1 {
		t.Errorf("info fetched %d times", n)
	}
	pg, err := c.Trades(ctx, c.Address(), Range{Before: "9.0", Limit: 2})
	if err != nil || len(pg.Items) != 1 || pg.Next != "8.0" {
		t.Fatalf("trades %+v, %v", pg, err)
	}
	cr, err := c.Credits(ctx, c.Address(), Range{})
	if err != nil || len(cr.Items) != 1 || cr.Items[0].Kind != flow.CreditClosed || cr.Items[0].Market != market {
		t.Fatalf("credits %+v, %v", cr, err)
	}

	// without a key, commands are refused before any request
	ro := New(Config{Trading: srv.URL, Monitor: srv.URL}, nil)
	if _, err := ro.Place(ctx, Order{}); !errors.Is(err, ErrNoKey) {
		t.Fatalf("place without key: %v", err)
	}
	var apiErr *APIError
	if _, err := ro.Book(ctx, market); !errors.As(err, &apiErr) || apiErr.Status != http.StatusNotFound || apiErr.Msg != "no such thing" {
		t.Fatalf("book: %v", err)
	}
}

func TestAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		io.WriteString(w, `{"error":"market closed"}`)
	}))
	defer srv.Close()
	_, err := New(Config{Monitor: srv.URL}, nil).Markets(context.Background())
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusConflict || apiErr.Msg != "market closed" {
		t.Fatalf("error %v", err)
	}
	if _, err := New(Config{}, nil).Markets(context.Background()); !errors.Is(err, errNoURL) {
		t.Fatalf("without url: %v", err)
	}
}

// Volume asks the monitor for a trader's volume since a time, under a price.
func TestVolume(t *testing.T) {
	a := common.HexToAddress("0x00000000000000000000000000000000000000aa")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/accounts/"+a.Hex()+"/volume" || r.URL.Query().Get("since") != "2026-12-10T08:00:00Z" || r.URL.Query().Get("maxPrice") != "500" {
			t.Errorf("request %s", r.URL)
		}
		io.WriteString(w, `{"settled":25000000,"pending":5000000}`)
	}))
	defer srv.Close()
	since := time.Date(2026, 12, 10, 9, 0, 0, 0, time.FixedZone("CET", 3600))
	v, err := New(Config{Monitor: srv.URL}, nil).Volume(context.Background(), a, since, 500)
	if err != nil || v != (flow.Volume{Settled: 25 * flow.USD, Pending: 5 * flow.USD}) {
		t.Fatalf("volume %+v, %v", v, err)
	}
}

func key(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	k, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestTicker(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ticker" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, ": heartbeat\n\n"+
			"event: price\ndata: {\"asset\":\"btc\",\"price\":\"97000.12\",\"time\":\"2026-01-01T00:00:00Z\"}\n\n"+
			"event: other\ndata: {}\n\n"+
			"event: touch\r\ndata: {\"market\":5,\"bid\":480,\"ask\":null,\"time\":\"2026-01-01T00:00:01Z\"}\r\n\r\n")
	}))
	defer srv.Close()
	tk, err := New(Config{Monitor: srv.URL}, nil).Ticker(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer tk.Close()
	if e, err := tk.Read(); err != nil || e.(flow.PriceEvent).Asset != "btc" || *e.(flow.PriceEvent).Price != "97000.12" {
		t.Fatalf("price %+v, %v", e, err)
	}
	e, err := tk.Read()
	if to, ok := e.(flow.TouchEvent); err != nil || !ok || to.Market != 5 || *to.Bid != 480 || to.Ask != nil {
		t.Fatalf("touch %+v, %v", e, err)
	}
	if _, err := tk.Read(); err != io.EOF {
		t.Fatalf("end: %v", err)
	}
}
