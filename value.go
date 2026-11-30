package flow

// Valuing positions and accounts, for clients: the services serve the
// inputs (an account's cash and positions, the books' best prices) but no
// value, as values move with every book.

// Mid returns the mid of a best bid and ask, as a YES price in µUSD per
// contract: exact, half ticks included.
func Mid(bid, ask Tick) Micros {
	return Micros(bid+ask) * 500
}

// Mid returns the book's mid (see Mid); false if a side is empty.
func (b Book) Mid() (Micros, bool) {
	if len(b.Bids) == 0 || len(b.Asks) == 0 {
		return 0, false
	}
	return Mid(b.Bids[0].Price, b.Asks[0].Price), true
}

// Mid returns the touch's mid (see Mid); false if a side is empty.
func (t TouchEvent) Mid() (Micros, bool) {
	if t.Bid == nil || t.Ask == nil {
		return 0, false
	}
	return Mid(*t.Bid, *t.Ask), true
}

// Value returns what p is worth at YES price yes, in µUSD per contract:
// its YES contracts at yes, or its NO contracts at USD − yes.
func (p Position) Value(yes Micros) Micros {
	if p.Qty < 0 {
		return Micros(-p.Qty) * (USD - yes)
	}
	return Micros(p.Qty) * yes
}

// PnL returns p's unrealized profit at YES price yes: its value less its
// cost, without fees.
func (p Position) PnL(yes Micros) Micros {
	return p.Value(yes) - p.Cost
}

// Equity returns a's cash plus the value of each of its positions at its
// market's YES price in prices, such as the mids. A position whose market
// has no price is counted at its cost, and ok is false.
func Equity(a Account, prices map[MarketID]Micros) (equity Micros, ok bool) {
	equity, ok = a.Cash, true
	for _, p := range a.Positions {
		yes, priced := prices[p.Market]
		if !priced {
			equity += p.Cost
			ok = false
			continue
		}
		equity += p.Value(yes)
	}
	return equity, ok
}
