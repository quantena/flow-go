package flow

import "time"

// The monitor's ticker, at GET /ticker: Server-Sent Events of two kinds,
// each at most 4 a second per asset or market, the latest of each at once:
//
//   - "price", a PriceEvent: an asset's index, the price markets settle on
//   - "touch", a TouchEvent: a listed market's best bid and ask; once the
//     market is settled, a last one with both null, then none

// PriceEvent is an asset's index price at Time; Price is null while there
// is none.
type PriceEvent struct {
	Asset string    `json:"asset"` // its name
	Price *string   `json:"price"` // in USD, such as "97123.45"
	Time  time.Time `json:"time"`
}

// TouchEvent is a market's best bid and ask at Time; each is null while
// its side of the book is empty.
type TouchEvent struct {
	Market MarketID  `json:"market"`
	Bid    *Tick     `json:"bid"`
	Ask    *Tick     `json:"ask"`
	Time   time.Time `json:"time"`
}
