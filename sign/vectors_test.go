package sign

import (
	"bytes"
	"encoding/json"
	"flag"
	"math/big"
	"os"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/common/math"
	"github.com/ethereum/go-ethereum/crypto"
)

var update = flag.Bool("update", false, "rewrite testdata/vectors.json")

const vectorsFile = "testdata/vectors.json"

// Vectors are signed commands for other implementations of this package,
// such as flow-ts, to reproduce: each hash, and each signature by Key,
// in the form wallets produce (v 27 or 28). Signatures are deterministic
// (RFC 6979).
type Vectors struct {
	ChainID    uint64                `json:"chainId"`
	Key        hexutil.Bytes         `json:"key"`
	Address    common.Address        `json:"address"`
	Orders     []Vector[Order]       `json:"orders"`
	Cancels    []Vector[common.Hash] `json:"cancels"`
	CancelAlls []Vector[CancelAll]   `json:"cancelAlls"`
	Withdraws  []Vector[Withdraw]    `json:"withdraws"`
}

type Vector[T any] struct {
	Message   T             `json:"message"`
	Hash      common.Hash   `json:"hash"`
	Signature hexutil.Bytes `json:"signature"`
}

func vectors(t *testing.T) Vectors {
	// a well-known development key: never holds funds
	key, err := crypto.HexToECDSA("ac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80")
	if err != nil {
		t.Fatal(err)
	}
	a := crypto.PubkeyToAddress(key.PublicKey)
	d := NewDomain(chainID)
	sig := func(h common.Hash) hexutil.Bytes {
		s, err := Sign(h, key)
		if err != nil {
			t.Fatal(err)
		}
		s[64] += 27
		return s
	}
	btc, eth := uint64(1)<<40|1_764_147_600, uint64(2)<<40|1_764_147_900 // market ids
	v := Vectors{ChainID: chainID, Key: crypto.FromECDSA(key), Address: a}
	salt := func(x *big.Int) *math.HexOrDecimal256 { return (*math.HexOrDecimal256)(x) }
	max256 := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 256), big.NewInt(1))
	for _, o := range []Order{
		{Trader: a, Market: btc, Side: 1, Price: 480, Qty: 25, TIF: 1, Salt: salt(big.NewInt(1))},
		{Trader: a, Market: eth, Side: 2, Price: 999, Qty: 1_000_000_000, TIF: 2, MaxCost: 7_000_000, Salt: salt(max256)},
		{Trader: a, Market: eth, Side: 1, Price: 1, Qty: 3, TIF: 3, Salt: salt(new(big.Int).Lsh(big.NewInt(1), 127))},
		{Trader: a, Market: eth, Side: 2, Price: 550, Qty: 10, TIF: 1, PostOnly: true, MaxCost: 4_500_000, Salt: salt(big.NewInt(0))},
	} {
		h, err := d.OrderHash(o)
		if err != nil {
			t.Fatal(err)
		}
		v.Orders = append(v.Orders, Vector[Order]{o, h, sig(h)})
	}
	for _, o := range v.Orders[:2] {
		h := d.CancelHash(o.Hash)
		v.Cancels = append(v.Cancels, Vector[common.Hash]{o.Hash, h, sig(h)})
	}
	for _, c := range []CancelAll{
		{Trader: a, Market: 0, Timestamp: 1_764_147_600_123},
		{Trader: a, Market: eth, Timestamp: 1_764_147_600_124},
	} {
		h := d.CancelAllHash(c)
		v.CancelAlls = append(v.CancelAlls, Vector[CancelAll]{c, h, sig(h)})
	}
	for _, w := range []Withdraw{
		{Trader: a, Amount: 2_000_000, Fee: 10_000, Nonce: 0},
		{Trader: a, Amount: 1_000_000_000_000, Fee: 250_000, Nonce: 17},
	} {
		h := d.WithdrawHash(w)
		v.Withdraws = append(v.Withdraws, Vector[Withdraw]{w, h, sig(h)})
	}
	return v
}

// TestVectors checks that testdata/vectors.json is current; -update
// rewrites it.
func TestVectors(t *testing.T) {
	b, err := json.MarshalIndent(vectors(t), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	b = append(b, '\n')
	if *update {
		if err := os.WriteFile(vectorsFile, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	have, err := os.ReadFile(vectorsFile)
	if err != nil || !bytes.Equal(have, b) {
		t.Fatalf("%s is stale (%v): go test ./sign -update", vectorsFile, err)
	}
	var v Vectors
	if err := json.Unmarshal(have, &v); err != nil {
		t.Fatal(err)
	}
	for _, o := range v.Orders {
		if a, err := Signer(o.Hash, o.Signature); err != nil || a != v.Address {
			t.Fatalf("order signed by %s, %v", a, err)
		}
	}
}
