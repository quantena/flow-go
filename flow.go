// Package flow is the API of flow, a venue for binary markets over short
// windows: whether an asset's USD price ends a window above where it
// started, or whether a game scores within a window of its clock. It holds
// the units, the JSON forms of the trading service's and the monitor's
// answers, and the monitor's feed messages.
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

// Asset is the code of an asset markets are listed on. Assets are
// registered and retired while the venue runs, and a code is never reused:
// Info lists the assets registered now.
type Asset uint32

// Kind is what an asset's markets are on.
type Kind string

const (
	// KindPrice markets ask whether the asset's USD price ends a window
	// above where it started; windows are of wall-clock time.
	KindPrice Kind = "price"
	// KindScore markets ask whether a game scores within a window of its
	// game clock.
	KindScore Kind = "score"
)

// MarketID identifies a market: its asset's code in the high 32 bits, the
// offset of its window in the low 32. A price market's offset is its start
// in Unix seconds; a score market's is the second of game time its window
// starts at.
type MarketID uint64

const offsetBits = 32

// NewMarketID returns the id of asset a's market whose window starts at
// offset.
func NewMarketID(a Asset, offset uint32) MarketID {
	return MarketID(uint64(a)<<offsetBits | uint64(offset))
}

// Asset returns the market's asset.
func (id MarketID) Asset() Asset {
	return Asset(uint64(id) >> offsetBits)
}

// Offset returns the start of the market's window: Unix seconds for a
// price market, game seconds for a score market.
func (id MarketID) Offset() uint32 {
	return uint32(id)
}
