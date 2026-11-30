package flow

import "testing"

func TestMarketID(t *testing.T) {
	id := NewMarketID(2, 1_800_000_000)
	if id != 2200823255552 || id.Asset() != 2 || id.Start() != 1_800_000_000 {
		t.Fatalf("id %d: asset %d, start %d", id, id.Asset(), id.Start())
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
