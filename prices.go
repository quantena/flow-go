package flow

import "time"

// The monitor's price stream, at GET /prices: Server-Sent Events. Each
// asset's index, the price markets settle on, arrives as a "price" event
// whose data is a PriceEvent: at most 4 a second per asset, the latest of
// each asset at once.

// PriceEvent is an asset's index price at Time; Price is null while there
// is none.
type PriceEvent struct {
	Asset string    `json:"asset"` // its name
	Price *string   `json:"price"` // in USD, such as "97123.45"
	Time  time.Time `json:"time"`
}
