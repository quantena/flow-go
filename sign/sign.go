// Package sign hashes the trader's commands to flow, orders, cancels,
// cancels of all orders and withdrawals, for wallets to sign with EIP-712
// (eth_signTypedData_v4) under the domain
//
//	EIP712Domain(string name,string version,uint256 chainId)
//
// with name "flow" and version "1". The EIP-712 digest of an order is its
// hash, which identifies it.
package sign

import (
	"crypto/ecdsa"
	"encoding/binary"
	"errors"
	"fmt"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/math"
	"github.com/ethereum/go-ethereum/crypto"
)

const (
	Name    = "flow"
	Version = "1"

	domainType    = "EIP712Domain(string name,string version,uint256 chainId)"
	orderType     = "Order(address trader,uint64 market,uint8 side,uint16 price,uint64 qty,uint8 tif,bool postOnly,uint64 maxCost,uint256 salt)"
	cancelType    = "Cancel(bytes32 order)"
	cancelAllType = "CancelAll(address trader,uint64 market,uint64 timestamp)"
	withdrawType  = "Withdraw(address trader,uint64 amount,uint64 fee,uint64 nonce)"
)

var (
	ErrSignature = errors.New("invalid signature")
	ErrSalt      = errors.New("salt must be a non-negative 256-bit integer")
)

var (
	domainTypeHash    = crypto.Keccak256Hash([]byte(domainType))
	orderTypeHash     = crypto.Keccak256Hash([]byte(orderType))
	cancelTypeHash    = crypto.Keccak256Hash([]byte(cancelType))
	cancelAllTypeHash = crypto.Keccak256Hash([]byte(cancelAllType))
	withdrawTypeHash  = crypto.Keccak256Hash([]byte(withdrawType))
)

// Withdraw is a withdrawal as the trader signs it; its JSON form is the
// request body. Amount is debited; Fee, which the trader agrees to, is
// kept from it and the rest is paid to the trader's address; both in µUSD.
// Nonce is the number of withdrawals the trader requested before (see
// flow.Account), so a signed withdrawal is accepted once.
type Withdraw struct {
	Trader common.Address `json:"trader"`
	Amount uint64         `json:"amount"`
	Fee    uint64         `json:"fee"`
	Nonce  uint64         `json:"nonce"`
}

// CancelAll cancels all of a trader's resting orders, as the trader signs
// it; its JSON form is the request body. Market is a market's id (see
// flow.MarketID), or 0 for every market. Timestamp, in Unix milliseconds,
// makes the signature good once: each must be later than the trader's last.
type CancelAll struct {
	Trader    common.Address `json:"trader"`
	Market    uint64         `json:"market"`
	Timestamp uint64         `json:"timestamp"`
}

// Order is an order as the trader signs it; its JSON form is the request
// body. Market is the market's id (see flow.MarketID); Side, Price, Qty
// and TIF are as flow's (side 1 buy, 2 sell; tif 1 GTC, 2 IOC, 3 FOK;
// price in 0.001 USD). MaxCost, in µUSD, caps what the order spends: per
// contract its price (a sell's 1 − price) plus the taker fee; 0 for no cap,
// and not with FOK. Salt makes otherwise equal orders distinct.
type Order struct {
	Trader   common.Address        `json:"trader"`
	Market   uint64                `json:"market"`
	Side     uint8                 `json:"side"`
	Price    uint16                `json:"price"`
	Qty      uint64                `json:"qty"`
	TIF      uint8                 `json:"tif"`
	PostOnly bool                  `json:"postOnly"`
	MaxCost  uint64                `json:"maxCost,omitempty"`
	Salt     *math.HexOrDecimal256 `json:"salt"`
}

// Domain is the signing domain of one chain.
type Domain struct {
	separator common.Hash
}

// NewDomain returns the domain for chain id chainID.
func NewDomain(chainID uint64) Domain {
	return Domain{separator: crypto.Keccak256Hash(
		domainTypeHash[:],
		crypto.Keccak256([]byte(Name)),
		crypto.Keccak256([]byte(Version)),
		word(chainID),
	)}
}

// OrderHash returns the EIP-712 digest of o.
func (d Domain) OrderHash(o Order) (common.Hash, error) {
	salt := (*big.Int)(o.Salt)
	if salt == nil || salt.Sign() < 0 || salt.BitLen() > 256 {
		return common.Hash{}, ErrSalt
	}
	var postOnly uint64
	if o.PostOnly {
		postOnly = 1
	}
	s := crypto.Keccak256(
		orderTypeHash[:],
		common.LeftPadBytes(o.Trader[:], 32),
		word(o.Market),
		word(uint64(o.Side)),
		word(uint64(o.Price)),
		word(o.Qty),
		word(uint64(o.TIF)),
		word(postOnly),
		word(o.MaxCost),
		math.U256Bytes(new(big.Int).Set(salt)),
	)
	return d.digest(s), nil
}

// CancelHash returns the EIP-712 digest of a cancel of order h.
func (d Domain) CancelHash(h common.Hash) common.Hash {
	return d.digest(crypto.Keccak256(cancelTypeHash[:], h[:]))
}

// CancelAllHash returns the EIP-712 digest of c.
func (d Domain) CancelAllHash(c CancelAll) common.Hash {
	return d.digest(crypto.Keccak256(
		cancelAllTypeHash[:],
		common.LeftPadBytes(c.Trader[:], 32),
		word(c.Market),
		word(c.Timestamp),
	))
}

// WithdrawHash returns the EIP-712 digest of w.
func (d Domain) WithdrawHash(w Withdraw) common.Hash {
	return d.digest(crypto.Keccak256(
		withdrawTypeHash[:],
		common.LeftPadBytes(w.Trader[:], 32),
		word(w.Amount),
		word(w.Fee),
		word(w.Nonce),
	))
}

func (d Domain) digest(structHash []byte) common.Hash {
	return crypto.Keccak256Hash([]byte{0x19, 0x01}, d.separator[:], structHash)
}

// Sign signs digest h with key, as a wallet does: r, s, v with v 0 or 1.
func Sign(h common.Hash, key *ecdsa.PrivateKey) ([]byte, error) {
	return crypto.Sign(h[:], key)
}

// Signer returns the address whose key produced the 65-byte signature sig
// (r, s, v with v 0, 1, 27 or 28) of digest h. High-s signatures are
// rejected.
func Signer(h common.Hash, sig []byte) (common.Address, error) {
	if len(sig) != crypto.SignatureLength {
		return common.Address{}, fmt.Errorf("%w: length %d", ErrSignature, len(sig))
	}
	v := sig[crypto.RecoveryIDOffset]
	if v >= 27 {
		v -= 27
	}
	r, s := new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:64])
	if !crypto.ValidateSignatureValues(v, r, s, true) {
		return common.Address{}, ErrSignature
	}
	rsv := make([]byte, crypto.SignatureLength)
	copy(rsv, sig)
	rsv[crypto.RecoveryIDOffset] = v
	pub, err := crypto.SigToPub(h[:], rsv)
	if err != nil {
		return common.Address{}, fmt.Errorf("%w: %v", ErrSignature, err)
	}
	return crypto.PubkeyToAddress(*pub), nil
}

// word encodes x as a 32-byte ABI word.
func word(x uint64) []byte {
	var w [32]byte
	binary.BigEndian.PutUint64(w[24:], x)
	return w[:]
}
