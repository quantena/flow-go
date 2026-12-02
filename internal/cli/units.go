package cli

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
	flow "github.com/quantena/flow-go"
)

// parseMarket parses a market as <asset>:<offset> (the start of its
// window: Unix seconds for a price asset, game seconds for a score asset),
// for a price asset also <asset>:now (the window under way) and
// <asset>:next (the window after), or as its id.
func (r *runner) parseMarket(s string) (flow.MarketID, error) {
	name, when, ok := strings.Cut(s, ":")
	if !ok {
		id, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("market %q: want <asset>:<offset>, <asset>:now, <asset>:next or an id", s)
		}
		if _, ok := r.assets[flow.MarketID(id).Asset()]; !ok {
			return 0, fmt.Errorf("market %q: unknown asset", s)
		}
		return flow.MarketID(id), nil
	}
	a, ok := r.asset(name)
	if !ok {
		return 0, fmt.Errorf("market %q: unknown asset %q", s, name)
	}
	w := a.WindowSecs
	if when == "now" || when == "next" {
		if a.Kind != flow.KindPrice {
			return 0, fmt.Errorf("market %q: %s and next are for price assets", s, when)
		}
		cur := r.now().Unix() / w * w
		if when == "next" {
			cur += w
		}
		return flow.NewMarketID(a.Code, uint32(cur)), nil
	}
	off, err := strconv.ParseUint(when, 10, 32)
	if err != nil || off%uint64(w) != 0 {
		return 0, fmt.Errorf("market %q: the offset must be a multiple of %ds", s, w)
	}
	return flow.NewMarketID(a.Code, uint32(off)), nil
}

// asset returns the asset named name, in any case.
func (r *runner) asset(name string) (flow.AssetInfo, bool) {
	for _, a := range r.assets {
		if strings.EqualFold(a.Name, name) {
			return a, true
		}
	}
	return flow.AssetInfo{}, false
}

// ref renders a market id as parseMarket reads it.
func (r *runner) ref(id flow.MarketID) string {
	name := fmt.Sprintf("asset%d", id.Asset())
	if a, ok := r.assets[id.Asset()]; ok {
		name = a.Name
	}
	return name + ":" + strconv.FormatUint(uint64(id.Offset()), 10)
}

// window renders market id's window: wall-clock time in UTC for a price
// market, game time for a score market.
func (r *runner) window(id flow.MarketID) string {
	a, ok := r.assets[id.Asset()]
	if !ok {
		return "-"
	}
	from := int64(id.Offset())
	if a.Kind == flow.KindScore {
		return gameTime(from) + "–" + gameTime(from+a.WindowSecs)
	}
	s := time.Unix(from, 0).UTC()
	return s.Format("Jan 02 15:04") + "–" + s.Add(time.Duration(a.WindowSecs)*time.Second).Format("15:04")
}

// gameTime renders seconds of game time as minutes and seconds.
func gameTime(s int64) string {
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// parsePrice parses a contract's price in USD, such as 0.55, to ticks of
// 0.001 USD.
func parsePrice(s string) (flow.Tick, error) {
	m, err := parseFixed(s, 3)
	if err != nil || m < int64(flow.MinTick) || m > int64(flow.MaxTick) {
		return 0, fmt.Errorf("price %q: want 0.001 to 0.999 USD", s)
	}
	return flow.Tick(m), nil
}

func price(p flow.Tick) string {
	return fmt.Sprintf("%d.%03d", p/1000, p%1000)
}

// midPrice renders a YES price in µUSD, such as a mid, to the half tick:
// 0.500 or 0.5005.
func midPrice(m flow.Micros) string {
	s := fmt.Sprintf("%d.%04d", m/1_000_000, m%1_000_000/100)
	if strings.HasSuffix(s, "0") {
		s = s[:len(s)-1]
	}
	return s
}

// parseUSD parses an amount of USD, such as 12.5, to µUSD.
func parseUSD(s string) (flow.Micros, error) {
	m, err := parseFixed(s, 6)
	if err != nil || m <= 0 {
		return 0, fmt.Errorf("amount %q: want a positive amount of USD, to 6 decimals", s)
	}
	return flow.Micros(m), nil
}

// usd renders µUSD as USD, with 2 to 6 decimals.
func usd(m flow.Micros) string {
	sign := ""
	if m < 0 {
		sign, m = "-", -m
	}
	frac := strings.TrimRight(fmt.Sprintf("%06d", m%1_000_000), "0")
	for len(frac) < 2 {
		frac += "0"
	}
	return fmt.Sprintf("%s%d.%s", sign, m/1_000_000, frac)
}

// parseFixed parses a non-negative decimal with at most places decimals
// to an integer of 10^-places units.
func parseFixed(s string, places int) (int64, error) {
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" && frac == "" || len(frac) > places || strings.HasPrefix(whole, "+") || strings.HasPrefix(whole, "-") {
		return 0, errors.New("invalid decimal")
	}
	if whole == "" {
		whole = "0"
	}
	frac += strings.Repeat("0", places-len(frac))
	if len(whole) > 18-places {
		return 0, errors.New("too large")
	}
	n, err := strconv.ParseUint(whole+frac, 10, 63)
	if err != nil {
		return 0, err
	}
	return int64(n), nil
}

func side(s flow.Side) string {
	if s == flow.Buy {
		return "buy"
	}
	return "sell"
}

// position renders a position: YES contracts when positive, NO when
// negative.
func position(q flow.Qty) string {
	if q < 0 {
		return fmt.Sprintf("%d NO", -q)
	}
	return fmt.Sprintf("%d YES", q)
}

func parseAddress(s string) (common.Address, error) {
	if !common.IsHexAddress(s) {
		return common.Address{}, fmt.Errorf("invalid address %q", s)
	}
	return common.HexToAddress(s), nil
}

func parseHash(s string) (common.Hash, error) {
	b := common.FromHex(s)
	if len(b) != common.HashLength || !strings.HasPrefix(s, "0x") {
		return common.Hash{}, fmt.Errorf("invalid order hash %q", s)
	}
	return common.BytesToHash(b), nil
}
