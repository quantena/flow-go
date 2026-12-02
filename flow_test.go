package flow

import "testing"

func TestMarketID(t *testing.T) {
	id := NewMarketID(2, 1_800_000_000)
	if id != 2<<32|1_800_000_000 || id.Asset() != 2 || id.Offset() != 1_800_000_000 {
		t.Fatalf("id %d: asset %d, offset %d", id, id.Asset(), id.Offset())
	}
	if id := NewMarketID(1<<32-1, 1<<32-1); id.Asset() != 1<<32-1 || id.Offset() != 1<<32-1 {
		t.Fatalf("id %d: asset %d, offset %d", id, id.Asset(), id.Offset())
	}
}

func TestDecode(t *testing.T) {
	m, err := Decode([]byte(`{"type":"fill","seq":3,"address":"0x00000000000000000000000000000000000000a1","market":5,"side":2,"price":550,"qty":1,"role":"maker","pnl":-20}`))
	f, ok := m.(*FillMsg)
	if err != nil || !ok || f.Seq != 3 || f.Side != Sell || f.Price != 550 || f.Role != "maker" || f.PnL != -20 {
		t.Fatalf("%+v, %v", m, err)
	}
	if _, err := Decode([]byte(`{"type":"nope"}`)); err == nil {
		t.Fatal("unknown type decoded")
	}
}

func TestValue(t *testing.T) {
	if m := Mid(480, 521); m != 500_500 {
		t.Fatalf("mid %d", m)
	}
	if _, ok := (Book{Bids: []Lot{{Price: 480, Qty: 1}}}).Mid(); ok {
		t.Fatal("mid of a one-sided book")
	}
	bid, ask := Tick(480), Tick(520)
	if m, ok := (TouchEvent{Bid: &bid, Ask: &ask}).Mid(); !ok || m != 500_000 {
		t.Fatalf("touch mid %d, %v", m, ok)
	}
	long := Position{Market: 1, Qty: 2, Cost: 800_000}   // 2 YES at 0.40
	short := Position{Market: 2, Qty: -3, Cost: 900_000} // 3 NO at 0.30
	if v, pnl := long.Value(500_000), long.PnL(500_000); v != 1_000_000 || pnl != 200_000 {
		t.Fatalf("long %d, %d", v, pnl)
	}
	if v, pnl := short.Value(600_000), short.PnL(600_000); v != 1_200_000 || pnl != 300_000 {
		t.Fatalf("short %d, %d", v, pnl)
	}
	a := Account{Cash: 5_000_000, Positions: []Position{long, short}}
	if eq, ok := Equity(a, map[MarketID]Micros{1: 500_000, 2: 600_000}); !ok || eq != 7_200_000 {
		t.Fatalf("equity %d, %v", eq, ok)
	}
	// unpriced: at cost
	if eq, ok := Equity(a, map[MarketID]Micros{1: 500_000}); ok || eq != 6_900_000 {
		t.Fatalf("equity %d, %v", eq, ok)
	}
}
