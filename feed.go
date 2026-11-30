package flow

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/ethereum/go-ethereum/common"
)

// The monitor's feed, at GET /feed: a WebSocket. A client sends Requests;
// every message it receives has a "type" naming its form, and Decode
// returns it as such. Seq numbers the state a message shows: later
// messages show later states.

// Channel is a feed's topic kind.
type Channel string

const (
	ChannelMarkets Channel = "markets"
	ChannelBook    Channel = "book"    // of a Market
	ChannelTrades  Channel = "trades"  // of a Market
	ChannelAccount Channel = "account" // of an Address
)

// Request subscribes to a topic, or unsubscribes from it: Op is
// "subscribe" or "unsubscribe".
type Request struct {
	Op      string         `json:"op"`
	Channel Channel        `json:"channel"`
	Market  MarketID       `json:"market,omitempty"`
	Address common.Address `json:"address,omitzero"`
}

// MarketsMsg is the listed markets, whole.
type MarketsMsg struct {
	Type    string   `json:"type"` // markets
	Seq     uint64   `json:"seq"`
	Markets []Market `json:"markets"`
}

// SettledMsg is a market just settled, with its outcome.
type SettledMsg struct {
	Type   string `json:"type"` // settled
	Seq    uint64 `json:"seq"`
	Market Market `json:"market"`
}

// BookMsg is a market's whole book.
type BookMsg struct {
	Type   string   `json:"type"` // book
	Seq    uint64   `json:"seq"`
	Market MarketID `json:"market"`
	Book
}

// LevelsMsg is the levels of a market's book that changed.
type LevelsMsg struct {
	Type   string   `json:"type"` // levels
	Seq    uint64   `json:"seq"`
	Market MarketID `json:"market"`
	Levels []Level  `json:"levels"`
}

// Level is a level of a book; a quantity of 0 means it is gone.
type Level struct {
	Side  Side `json:"side"`
	Price Tick `json:"price"`
	Qty   Qty  `json:"qty"`
}

// TradeMsg is a trade in a market.
type TradeMsg struct {
	Type   string    `json:"type"` // trade
	Seq    uint64    `json:"seq"`
	Market MarketID  `json:"market"`
	Side   Side      `json:"side"` // the taker's
	Price  Tick      `json:"price"`
	Qty    Qty       `json:"qty"`
	Time   time.Time `json:"time"`
}

// AccountMsg is an account, whole.
type AccountMsg struct {
	Type    string  `json:"type"` // account
	Seq     uint64  `json:"seq"`
	Account Account `json:"account"`
}

// FillMsg is a trade of an account.
type FillMsg struct {
	Type    string         `json:"type"` // fill
	Seq     uint64         `json:"seq"`
	Address common.Address `json:"address"`
	Trade
}

// ErrorMsg answers a request that failed.
type ErrorMsg struct {
	Type  string `json:"type"` // error
	Error string `json:"error"`
}

// Decode returns the feed message msg as its form: *MarketsMsg,
// *SettledMsg, *BookMsg, *LevelsMsg, *TradeMsg, *AccountMsg, *FillMsg or
// *ErrorMsg.
func Decode(msg []byte) (any, error) {
	var head struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(msg, &head); err != nil {
		return nil, err
	}
	var v any
	switch head.Type {
	case "markets":
		v = &MarketsMsg{}
	case "settled":
		v = &SettledMsg{}
	case "book":
		v = &BookMsg{}
	case "levels":
		v = &LevelsMsg{}
	case "trade":
		v = &TradeMsg{}
	case "account":
		v = &AccountMsg{}
	case "fill":
		v = &FillMsg{}
	case "error":
		v = &ErrorMsg{}
	default:
		return nil, fmt.Errorf("unknown message type %q", head.Type)
	}
	if err := json.Unmarshal(msg, v); err != nil {
		return nil, fmt.Errorf("%s message: %w", head.Type, err)
	}
	return v, nil
}
