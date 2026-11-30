// Package flow is the API of flow, a venue for binary markets on whether
// an asset's USD price ends a time slot above where it started: the units,
// the JSON forms of the trading service's and the monitor's answers, and
// the monitor's feed messages.
//
// Each contract pays 1 USD to the winning side. Buying is long YES and
// selling is short YES, that is long NO. Prices are in ticks of 0.001 USD,
// from MinTick to MaxTick; quantities in contracts; cash in µUSD.
//
// Package sign signs the trader's commands; package client calls the
// services.
package flow

import "fmt"

// Tick is a price in units of 0.001 USD.
type Tick int32

const (
	MinTick Tick = 1
	MaxTick Tick = 999
)

// Qty is a number of contracts.
type Qty int64

// MaxQty is the largest quantity of an order.
const MaxQty Qty = 1_000_000_000

// Micros is an amount of USD in units of 10^-6, as the vault's token.
type Micros int64

// USD is one USD in µUSD: what a winning contract pays.
const USD Micros = 1_000_000

// Side is the side of an order or a trade.
type Side uint8

const (
	Buy  Side = iota + 1 // long YES
	Sell                 // short YES: long NO
)

// Opposite returns the other side.
func (s Side) Opposite() Side {
	if s == Buy {
		return Sell
	}
	return Buy
}

// String returns "buy" or "sell".
func (s Side) String() string {
	switch s {
	case Buy:
		return "buy"
	case Sell:
		return "sell"
	}
	return fmt.Sprintf("side(%d)", uint8(s))
}

// TIF is an order's time in force.
type TIF uint8

const (
	GTC TIF = iota + 1 // rest the unfilled remainder
	IOC                // cancel the unfilled remainder
	FOK                // fill completely or cancel without trading
)

// Asset is the code of an asset markets are listed on. Info lists the
// assets with their names.
type Asset uint8

// MarketID identifies a market: its asset's code in the high bits, its
// start in Unix seconds in the low 40.
type MarketID uint64

const startBits = 40

// NewMarketID returns the id of asset a's market starting at start, Unix
// seconds.
func NewMarketID(a Asset, start int64) MarketID {
	return MarketID(uint64(a)<<startBits | uint64(start))
}

// Asset returns the market's asset.
func (id MarketID) Asset() Asset {
	return Asset(uint64(id) >> startBits)
}

// Start returns the market's start, Unix seconds.
func (id MarketID) Start() int64 {
	return int64(uint64(id) & (1<<startBits - 1))
}
