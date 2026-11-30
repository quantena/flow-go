package sign

import (
	"errors"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/common/math"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/signer/core/apitypes"
)

const chainID = 84532

func testOrder() Order {
	return Order{
		Trader:   common.HexToAddress("0x00000000000000000000000000000000000000a1"),
		Market:   1764147600,
		Side:     2,
		Price:    480,
		Qty:      25,
		TIF:      1,
		PostOnly: true,
		MaxCost:  7_000_000,
		Salt:     (*math.HexOrDecimal256)(new(big.Int).Lsh(big.NewInt(1), 255)),
	}
}

var domainFields = []apitypes.Type{
	{Name: "name", Type: "string"},
	{Name: "version", Type: "string"},
	{Name: "chainId", Type: "uint256"},
}

func typed(primary string, fields []apitypes.Type, msg apitypes.TypedDataMessage) apitypes.TypedData {
	return apitypes.TypedData{
		Types:       apitypes.Types{"EIP712Domain": domainFields, primary: fields},
		PrimaryType: primary,
		Domain:      apitypes.TypedDataDomain{Name: Name, Version: Version, ChainId: math.NewHexOrDecimal256(chainID)},
		Message:     msg,
	}
}

// The hand-rolled encoding must match go-ethereum's generic EIP-712
// implementation, which wallets agree with.
func TestOrderHashMatchesEIP712(t *testing.T) {
	o := testOrder()
	got, err := NewDomain(chainID).OrderHash(o)
	if err != nil {
		t.Fatal(err)
	}
	want, _, err := apitypes.TypedDataAndHash(typed("Order", []apitypes.Type{
		{Name: "trader", Type: "address"},
		{Name: "market", Type: "uint64"},
		{Name: "side", Type: "uint8"},
		{Name: "price", Type: "uint16"},
		{Name: "qty", Type: "uint64"},
		{Name: "tif", Type: "uint8"},
		{Name: "postOnly", Type: "bool"},
		{Name: "maxCost", Type: "uint64"},
		{Name: "salt", Type: "uint256"},
	}, apitypes.TypedDataMessage{
		"trader":   o.Trader.Hex(),
		"market":   "1764147600",
		"side":     "2",
		"price":    "480",
		"qty":      "25",
		"tif":      "1",
		"postOnly": true,
		"maxCost":  "7000000",
		"salt":     (*big.Int)(o.Salt).String(),
	}))
	if err != nil {
		t.Fatal(err)
	}
	if got != common.BytesToHash(want) {
		t.Fatalf("hash %s, want %s", got, hexutil.Encode(want))
	}
}

func TestWithdrawHashMatchesEIP712(t *testing.T) {
	w := Withdraw{Trader: common.HexToAddress("0xa1"), Amount: 1_500_000, Fee: 10_000, Nonce: 3}
	want, _, err := apitypes.TypedDataAndHash(typed("Withdraw", []apitypes.Type{
		{Name: "trader", Type: "address"},
		{Name: "amount", Type: "uint64"},
		{Name: "fee", Type: "uint64"},
		{Name: "nonce", Type: "uint64"},
	}, apitypes.TypedDataMessage{
		"trader": w.Trader.Hex(),
		"amount": "1500000",
		"fee":    "10000",
		"nonce":  "3",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if got := NewDomain(chainID).WithdrawHash(w); got != common.BytesToHash(want) {
		t.Fatalf("hash %s, want %s", got, hexutil.Encode(want))
	}
}

func TestCancelAllHashMatchesEIP712(t *testing.T) {
	c := CancelAll{Trader: common.HexToAddress("0xa1"), Market: 1_800_000_000, Timestamp: 1_800_000_000_123}
	want, _, err := apitypes.TypedDataAndHash(typed("CancelAll", []apitypes.Type{
		{Name: "trader", Type: "address"},
		{Name: "market", Type: "uint64"},
		{Name: "timestamp", Type: "uint64"},
	}, apitypes.TypedDataMessage{
		"trader":    c.Trader.Hex(),
		"market":    "1800000000",
		"timestamp": "1800000000123",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if got := NewDomain(chainID).CancelAllHash(c); got != common.BytesToHash(want) {
		t.Fatalf("hash %s, want %s", got, hexutil.Encode(want))
	}
}

func TestCancelHashMatchesEIP712(t *testing.T) {
	h := common.HexToHash("0xabc")
	want, _, err := apitypes.TypedDataAndHash(typed("Cancel",
		[]apitypes.Type{{Name: "order", Type: "bytes32"}},
		apitypes.TypedDataMessage{"order": h.Hex()}))
	if err != nil {
		t.Fatal(err)
	}
	if got := NewDomain(chainID).CancelHash(h); got != common.BytesToHash(want) {
		t.Fatalf("hash %s, want %s", got, hexutil.Encode(want))
	}
}

func TestOrderHashCoversFields(t *testing.T) {
	d := NewDomain(chainID)
	base, _ := d.OrderHash(testOrder())
	for name, change := range map[string]func(*Order){
		"trader":   func(o *Order) { o.Trader[0] = 1 },
		"market":   func(o *Order) { o.Market++ },
		"side":     func(o *Order) { o.Side = 1 },
		"price":    func(o *Order) { o.Price++ },
		"qty":      func(o *Order) { o.Qty++ },
		"tif":      func(o *Order) { o.TIF = 2 },
		"postOnly": func(o *Order) { o.PostOnly = false },
		"maxCost":  func(o *Order) { o.MaxCost++ },
		"salt":     func(o *Order) { o.Salt = math.NewHexOrDecimal256(1) },
	} {
		o := testOrder()
		change(&o)
		if h, _ := d.OrderHash(o); h == base {
			t.Errorf("%s not covered by the hash", name)
		}
	}
	if h, _ := NewDomain(8453).OrderHash(testOrder()); h == base {
		t.Error("chain id not covered by the hash")
	}
}

func TestOrderHashRejectsSalt(t *testing.T) {
	d := NewDomain(chainID)
	for _, salt := range []*big.Int{nil, big.NewInt(-1), new(big.Int).Lsh(big.NewInt(1), 256)} {
		o := testOrder()
		o.Salt = (*math.HexOrDecimal256)(salt)
		if _, err := d.OrderHash(o); !errors.Is(err, ErrSalt) {
			t.Errorf("salt %v: err = %v", salt, err)
		}
	}
}

func TestSigner(t *testing.T) {
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	want := crypto.PubkeyToAddress(key.PublicKey)
	h := NewDomain(chainID).CancelHash(common.HexToHash("0x1"))
	sig, err := crypto.Sign(h[:], key)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Signer(h, sig); err != nil || got != want {
		t.Fatalf("v 0/1: %s, %v", got, err)
	}
	// wallets return v as 27 or 28
	sig[64] += 27
	if got, err := Signer(h, sig); err != nil || got != want {
		t.Fatalf("v 27/28: %s, %v", got, err)
	}
	// the malleable twin (n − s, flipped v) is rejected
	n := crypto.S256().Params().N
	s := new(big.Int).Sub(n, new(big.Int).SetBytes(sig[32:64]))
	twin := append(append(append([]byte{}, sig[:32]...), common.LeftPadBytes(s.Bytes(), 32)...), sig[64]^1)
	if _, err := Signer(h, twin); !errors.Is(err, ErrSignature) {
		t.Fatalf("high s: %v", err)
	}
	if _, err := Signer(h, sig[:64]); !errors.Is(err, ErrSignature) {
		t.Fatalf("short: %v", err)
	}
}
