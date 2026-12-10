package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	flow "github.com/quantena/flow-go"
	"github.com/quantena/flow-go/client"
)

const (
	btc flow.Asset = 1
	eth flow.Asset = 2
	nhl flow.Asset = 3
)

var info = flow.Info{ChainID: 84532, Assets: []flow.AssetInfo{
	{Code: btc, Name: "BTC", Kind: flow.KindPrice, WindowSecs: 300},
	{Code: eth, Name: "ETH", Kind: flow.KindPrice, WindowSecs: 300},
	{Code: nhl, Name: "NHL_TB_MON_261202", Kind: flow.KindScore, WindowSecs: 300},
}}

func TestParseMarket(t *testing.T) {
	r := &runner{
		now:    func() time.Time { return time.Unix(1_800_000_123, 0) },
		assets: map[flow.Asset]flow.AssetInfo{},
	}
	for _, a := range info.Assets {
		r.assets[a.Code] = a
	}
	for _, c := range []struct {
		in   string
		want flow.MarketID
	}{
		{"btc:now", flow.NewMarketID(btc, 1_800_000_000)},
		{"ETH:next", flow.NewMarketID(eth, 1_800_000_300)},
		{"BTC:1800000600", flow.NewMarketID(btc, 1_800_000_600)},
		{"10389934592", flow.NewMarketID(eth, 1_800_000_000)},
		{"NHL_TB_MON_261202:0", flow.NewMarketID(nhl, 0)},
		{"nhl_tb_mon_261202:900", flow.NewMarketID(nhl, 900)},
	} {
		if got, err := r.parseMarket(c.in); err != nil || got != c.want {
			t.Errorf("%s: %d, %v; want %d", c.in, got, err, c.want)
		}
	}
	for _, in := range []string{"doge:now", "btc:1800000001", "btc:", "btc:later", "1800000000", "x", "NHL_TB_MON_261202:now", "NHL_TB_MON_261202:100", "btc:4294967296"} {
		if _, err := r.parseMarket(in); err == nil {
			t.Errorf("%s parsed", in)
		}
	}
	if s := r.ref(flow.NewMarketID(eth, 1_800_000_300)); s != "ETH:1800000300" {
		t.Errorf("ref %s", s)
	}
	if s := r.window(flow.NewMarketID(nhl, 900)); s != "15:00–20:00" {
		t.Errorf("window %s", s)
	}
	if s := r.window(flow.NewMarketID(btc, 1_800_000_000)); s != "Jan 15 08:00–08:05" {
		t.Errorf("window %s", s)
	}
}

func TestUnits(t *testing.T) {
	for in, want := range map[string]flow.Tick{"0.55": 550, ".5": 500, "0.001": 1, "0.999": 999} {
		if got, err := parsePrice(in); err != nil || got != want {
			t.Errorf("price %s: %d, %v", in, got, err)
		}
	}
	for _, in := range []string{"1", "0", "0.0005", "-0.5", "0.5x", "", "."} {
		if _, err := parsePrice(in); err == nil {
			t.Errorf("price %s parsed", in)
		}
	}
	for in, want := range map[string]flow.Micros{"12.5": 12_500_000, "0.000001": 1, "3": 3_000_000} {
		if got, err := parseUSD(in); err != nil || got != want {
			t.Errorf("usd %s: %d, %v", in, got, err)
		}
	}
	for _, in := range []string{"0", "0.0000001", "-1", "1e3", "99999999999999"} {
		if _, err := parseUSD(in); err == nil {
			t.Errorf("usd %s parsed", in)
		}
	}
	for m, want := range map[flow.Micros]string{12_500_000: "12.50", 17_500: "0.0175", -1: "-0.000001", 0: "0.00"} {
		if got := usd(m); got != want {
			t.Errorf("usd %d: %s, want %s", m, got, want)
		}
	}
	if price(550) != "0.550" || position(-3) != "3 NO" || position(2) != "2 YES" {
		t.Error("price or position")
	}
}

// fake answers the info and the reads with fixed data.
func fake(t *testing.T, m flow.MarketID) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/info":
			json.NewEncoder(w).Encode(info)
		case "/markets":
			json.NewEncoder(w).Encode([]flow.Market{{ID: m, Asset: "ETH", Kind: flow.KindPrice, Open: true,
				Price: &flow.PriceWindow{Start: time.Unix(1_800_000_000, 0), End: time.Unix(1_800_000_300, 0), Threshold: "97000.00"}}})
		case "/markets/10389934592/book":
			json.NewEncoder(w).Encode(flow.Book{Bids: []flow.Lot{{Price: 400, Qty: 2}}, Asks: []flow.Lot{{Price: 600, Qty: 1}, {Price: 650, Qty: 3}}})
		case "/accounts/0x0000000000000000000000000000000000000002":
			json.NewEncoder(w).Encode(flow.Account{Positions: []flow.Position{{Market: m, Qty: -2, Cost: 900_000}}})
		default:
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"error":"no account"}`))
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func run(cfg Config, args ...string) (string, error) {
	var out bytes.Buffer
	err := Run(context.Background(), cfg, args, &out)
	return out.String(), err
}

func TestRun(t *testing.T) {
	m := flow.NewMarketID(eth, 1_800_000_000)
	url := fake(t, m).URL
	cfg := Config{Client: client.Config{Trading: url, Monitor: url}}

	out, err := run(cfg, "book", "ETH:1800000000")
	if err != nil {
		t.Fatal(err)
	}
	// asks above bids, the best nearest
	if i, j, k := strings.Index(out, "0.650"), strings.Index(out, "0.600"), strings.Index(out, "0.400"); i < 0 || i > j || j > k {
		t.Fatalf("book:\n%s", out)
	}
	out, err = run(cfg, "--json", "markets")
	var ms []flow.Market
	if err != nil || json.Unmarshal([]byte(out), &ms) != nil || len(ms) != 1 || ms[0].ID != m {
		t.Fatalf("markets json %q, %v", out, err)
	}
	if out, err := run(cfg, "markets"); err != nil || !strings.Contains(out, "ETH:1800000000") || !strings.Contains(out, "97000.00") {
		t.Fatalf("markets %q, %v", out, err)
	}
	if _, err := run(cfg, "account", "0x0000000000000000000000000000000000000001"); err == nil || !strings.Contains(err.Error(), "no account") {
		t.Fatalf("account: %v", err)
	}
	// short 2 YES (long 2 NO) for 0.90, the mid at 0.50: worth 1.00
	out, err = run(cfg, "account", "0x0000000000000000000000000000000000000002")
	if err != nil || !strings.Contains(out, "2 NO      0.90  0.45  0.500  0.10") {
		t.Fatalf("account %q, %v", out, err)
	}

	// what is missing is named
	if _, err := run(Config{}, "buy", "btc:next", "0.5", "1"); err == nil || !strings.Contains(err.Error(), "FLOW_TRADING_URL, FLOW_KEY") {
		t.Fatalf("buy without config: %v", err)
	}
	if _, err := run(cfg, "account"); err == nil || !strings.Contains(err.Error(), "give an address") {
		t.Fatalf("own account without key: %v", err)
	}
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	full := Config{Client: cfg.Client, Key: key}
	for _, args := range [][]string{
		{"buy", "btc:next", "0.5"},
		{"buy", "btc:next", "0.5", "1", "--ioc", "--fok"},
		{"history", "orders"},
		{"watch", "everything"},
		{"nope"},
	} {
		if _, err := run(full, args...); err == nil || !strings.Contains(err.Error(), "usage:") {
			t.Errorf("%v: %v", args, err)
		}
	}
	if _, err := run(full, "buy", "btc:next", "1.5", "1"); err == nil || !strings.Contains(err.Error(), "0.001 to 0.999") {
		t.Errorf("bad price: %v", err)
	}
	if out, err := run(Config{}); err != nil || !strings.HasPrefix(out, "usage:") {
		t.Errorf("no command: %q, %v", out, err)
	}
}

// A score market shows its halt and, before it settles, its result.
func TestScoreMarkets(t *testing.T) {
	const nhl = flow.Asset(3)
	r := &runner{now: time.Now, assets: map[flow.Asset]flow.AssetInfo{nhl: {Code: nhl, Name: "NHL_X", Kind: flow.KindScore, WindowSecs: 300}}}
	var b strings.Builder
	r.markets(&b, []flow.Market{
		{ID: flow.NewMarketID(nhl, 0), Kind: flow.KindScore, Score: &flow.ScoreWindow{From: 0, To: 300, Result: "void"}},
		{ID: flow.NewMarketID(nhl, 300), Kind: flow.KindScore, Open: true, Halted: true, Score: &flow.ScoreWindow{From: 300, To: 600}},
	})
	out := b.String()
	if !strings.Contains(out, "void (to settle)") || !strings.Contains(out, "NHL_X:300  5:00–10:00  halted") {
		t.Fatalf("markets:\n%s", out)
	}
}

// An account shows its credit only in a credit deployment.
func TestAccountCredit(t *testing.T) {
	r := &runner{now: time.Now}
	var b strings.Builder
	r.printAccount(&b, flow.Account{Cash: 50 * flow.USD}, nil)
	if strings.Contains(b.String(), "credit") {
		t.Fatalf("account without credit:\n%s", b.String())
	}
	b.Reset()
	exp := time.Date(2026, 12, 16, 12, 0, 0, 0, time.Local)
	since := exp.Add(-time.Hour)
	credits := []flow.Credit{{Amount: 20 * flow.USD, Expires: exp}, {Amount: 30 * flow.USD, Expires: exp.Add(time.Hour)}}
	r.printAccount(&b, flow.Account{Cash: 50 * flow.USD, Credits: credits, VolumeSince: &since}, nil)
	if !strings.Contains(b.String(), "credit         20.00 expires 2026-12-16 12:00:00") ||
		!strings.Contains(b.String(), "credit         30.00 expires 2026-12-16 13:00:00") ||
		!strings.Contains(b.String(), "volume since   2026-12-16 11:00:00") {
		t.Fatalf("account with credit:\n%s", b.String())
	}
}

// Info shows the credit terms only in a credit deployment.
func TestInfoCreditTerms(t *testing.T) {
	cfg := Config{Client: client.Config{Trading: fake(t, flow.NewMarketID(eth, 1_800_000_000)).URL}}
	if out, err := run(cfg, "info"); err != nil || strings.Contains(out, "credit") {
		t.Fatalf("info %q, %v", out, err)
	}
	info.Credit = &flow.CreditTerms{MaxPrice: 600, MaxCredit: 500 * flow.USD, ExpirySecs: 7 * 24 * 3600, WinCapPerc: 100, MinVolume: 25 * flow.USD, VolumeMultiple: 5, MaxOpenPrice: 500}
	t.Cleanup(func() { info.Credit = nil })
	out, err := run(cfg, "info")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"buy at 0.600 or less, sell at 0.400 or more",
		"500.00 unspent",
		"168h0m0s",
		"100% of cost",
		"25.00 and 5× the amount, of positions at 0.500 or less",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("credit info lacks %q:\n%s", want, out)
		}
	}
}

// A credit event shows what its kind carries.
func TestCreditDetail(t *testing.T) {
	r := &runner{now: time.Now}
	exp := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	tx := common.HexToHash("0xbeef")
	for _, c := range []struct {
		e    flow.CreditEvent
		want string
	}{
		{flow.CreditEvent{Kind: flow.CreditGranted, Expires: &exp}, "expires Dec 17 12:00:00"},
		{flow.CreditEvent{Kind: flow.CreditExpired}, ""},
		{flow.CreditEvent{Kind: flow.CreditWithdrawal, ID: 3, Fee: flow.USD}, "#3, fee 1.00, requested"},
		{flow.CreditEvent{Kind: flow.CreditWithdrawal, ID: 3, Fee: flow.USD, Paid: true, Tx: &tx}, "#3, fee 1.00, paid " + tx.Hex()},
	} {
		if got := r.creditDetail(c.e); got != c.want {
			t.Errorf("%+v: %q, want %q", c.e, got, c.want)
		}
	}
}
