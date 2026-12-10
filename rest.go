package flow

import (
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/quantena/flow-go/sign"
)

// Info is the trading service's GET /info: the chain commands are signed
// for, the vault deposits go to and its token, the fees and the assets
// registered, and in a credit deployment, its terms.
type Info struct {
	ChainID       uint64         `json:"chainId"`
	Vault         common.Address `json:"vault"`
	Token         common.Address `json:"token"`
	FeeRateBps    int64          `json:"feeRateBps"`       // taker fee: rate × p × (1 − p) per contract
	WithdrawalFee Micros         `json:"withdrawalFee"`    // kept from every withdrawal
	MinPayout     Micros         `json:"minPayout"`        // least a withdrawal pays out after its fee
	Credit        *CreditTerms   `json:"credit,omitempty"` // in a credit deployment only
	Assets        []AssetInfo    `json:"assets"`           // by code
}

// CreditTerms are the rules of a credit deployment.
//
// Credit pays at most MaxPrice for a contract of either side: buys are
// priced at it or below, sells at MaxTick + 1 − MaxPrice or above. A
// trader holds at most MaxCredit unspent: a grant is cut to what fits.
// Grants are spent oldest first, and what is unspent of one is taken back
// ExpirySecs after it was granted. A win gains at most WinCapPerc percent
// of what its positions cost.
//
// A withdrawal of gains needs volume in the real deployment's markets,
// counted since the trader's first grant or last withdrawal
// (Account.VolumeSince): at least MinVolume, and VolumeMultiple times the
// amount withdrawn. Volume is what the trader's positions held to
// settlement cost, fees included, of those that cost at most MaxOpenPrice
// a contract (see Volume).
type CreditTerms struct {
	MaxPrice       Tick   `json:"maxPrice"`
	MaxCredit      Micros `json:"maxCredit"`
	ExpirySecs     int64  `json:"expirySecs"`
	WinCapPerc     int64  `json:"winCapPerc"`
	MinVolume      Micros `json:"minVolume"`
	VolumeMultiple int64  `json:"volumeMultiple"`
	MaxOpenPrice   Tick   `json:"maxOpenPrice"`
}

// AssetInfo is a registered asset: its code, its name, such as "BTC" or
// "NHL_TB_MON_261202", what its markets are on, and the length of their
// windows: seconds of wall-clock time for a price asset, of game time for
// a score asset.
type AssetInfo struct {
	Code       Asset  `json:"code"`
	Name       string `json:"name"`
	Kind       Kind   `json:"kind"`
	WindowSecs int64  `json:"windowSecs"`
}

// Lot is a quantity at a price: a fill or a book level.
type Lot struct {
	Price Tick `json:"price"`
	Qty   Qty  `json:"qty"`
}

// Market is a market. It is open for orders until it closes; while its
// asset is halted, it takes no orders and has none resting. Once settled,
// it has an outcome: yes, no or void. A void market paid its pot back to
// the positions pro rata to their cost. Its window is in Price or Score,
// as its kind.
type Market struct {
	ID      MarketID     `json:"id"`
	Asset   string       `json:"asset"` // its name
	Kind    Kind         `json:"kind"`
	Open    bool         `json:"open"`
	Halted  bool         `json:"halted,omitempty"`
	Outcome string       `json:"outcome,omitempty"`
	Price   *PriceWindow `json:"price,omitempty"`
	Score   *ScoreWindow `json:"score,omitempty"`
}

// PriceWindow is a price market's window. Its outcome is yes if Close is
// above Threshold.
type PriceWindow struct {
	Start     time.Time `json:"start"`
	End       time.Time `json:"end"`                 // when trading stops
	Threshold string    `json:"threshold,omitempty"` // price at Start, once known
	Close     string    `json:"close,omitempty"`     // price at End, once known
}

// ScoreWindow is a score market's window, in seconds of game time from
// the start of the game: From included, To excluded. Its outcome is yes
// if the game scores within it, void if the window could not be decided.
// Result is that outcome as the oracle gave it, before the market settles.
type ScoreWindow struct {
	From   int64  `json:"from"`
	To     int64  `json:"to"`
	Result string `json:"result,omitempty"`
}

// Book is a market's book, best prices first.
type Book struct {
	Bids []Lot `json:"bids"`
	Asks []Lot `json:"asks"`
}

// Position is a net position: Qty > 0 is long YES, < 0 long NO. Cost is
// the cash paid to open it, without fees, so Cost / |Qty| is the average
// price paid per contract of the side held.
type Position struct {
	Market MarketID `json:"market"`
	Qty    Qty      `json:"qty"`
	Cost   Micros   `json:"cost"`
}

// Order is a resting order; Qty is what remains.
type Order struct {
	Hash   common.Hash `json:"hash"`
	Market MarketID    `json:"market"`
	Side   Side        `json:"side"`
	Price  Tick        `json:"price"`
	Qty    Qty         `json:"qty"`
}

// Withdrawal is a withdrawal requested.
type Withdrawal struct {
	ID     uint64 `json:"id"`
	Amount Micros `json:"amount"` // debited
	Fee    Micros `json:"fee"`    // kept from the amount
	Payout Micros `json:"payout"` // paid to the trader
}

// Account is a trader's account. Opening a position costs its maximum
// loss, and resting orders lock what they would cost if filled: Available
// is the cash neither holds.
//
// In a credit deployment, Cash is the unspent credit, the only money that
// can be bet, and Credits the grants it came from. What closing a position
// pays back leaves the cash: beyond the position's cost it is gains, which
// are Withdrawable and never bet. VolumeSince is when the volume a
// withdrawal of them needs is counted from (see CreditTerms).
type Account struct {
	Address         common.Address `json:"address"`
	Cash            Micros         `json:"cash"` // negative while in debt after a reorg
	Locked          Micros         `json:"locked"`
	Available       Micros         `json:"available"`
	Withdrawable    Micros         `json:"withdrawable"`          // available beyond deposits not yet final; with credit, the gains
	Credits         []Credit       `json:"credits,omitempty"`     // in a credit deployment, the grants with credit unspent, oldest first
	VolumeSince     *time.Time     `json:"volumeSince,omitempty"` // in a credit deployment, once granted
	WithdrawalNonce uint64         `json:"withdrawalNonce"`       // to sign the next withdrawal with
	Positions       []Position     `json:"positions"`
	Orders          []Order        `json:"orders"`
	Withdrawals     []Withdrawal   `json:"withdrawals"` // requested, payment not yet confirmed
}

// Credit is a grant of credit: what is unspent of it, and when that is
// taken back.
type Credit struct {
	Amount  Micros    `json:"amount"`
	Expires time.Time `json:"expires"`
}

// CreditGrant is what the trading service's POST /credit granted: Granted,
// the amount asked cut to what keeps the trader within MaxCredit, and the
// trader's Credits after it.
type CreditGrant struct {
	Granted Micros   `json:"granted"`
	Credits []Credit `json:"credits"`
}

// Volume is a trader's volume in a deployment's markets since a time, of
// positions that cost at most a price a contract, fees included (the
// monitor's GET /accounts/{a}/volume). Settled is what the positions that
// settled since then cost, of those opened since then and never closed, in
// full or in part, and not void. Pending is what those open now cost, fees
// and closes not looked at.
type Volume struct {
	Settled Micros `json:"settled"`
	Pending Micros `json:"pending"`
}

// Page is a page of history, newest first. Next, if set, is the key to ask
// for the page before it with.
type Page[T any] struct {
	Items []T    `json:"items"`
	Next  string `json:"next,omitempty"`
}

// Trade is a trade of an account.
type Trade struct {
	Time   time.Time `json:"time"`
	Market MarketID  `json:"market"`
	Side   Side      `json:"side"` // the account's
	Price  Tick      `json:"price"`
	Qty    Qty       `json:"qty"`
	Role   string    `json:"role"` // maker or taker
	Fee    Micros    `json:"fee"`  // paid by the account
	PnL    Micros    `json:"pnl"`  // realized by the account closing, without fees
}

// Deposit is a deposit credited to an account or, removed, taken back
// after a reorg.
type Deposit struct {
	Time    time.Time   `json:"time"`
	ID      uint64      `json:"id"`
	Amount  Micros      `json:"amount"`
	Tx      common.Hash `json:"tx"`
	Block   uint64      `json:"block"`
	Removed bool        `json:"removed"`
}

// WithdrawalEvent is a withdrawal requested or, paid, paid by Tx.
type WithdrawalEvent struct {
	Time   time.Time    `json:"time"`
	ID     uint64       `json:"id"`
	Amount Micros       `json:"amount"` // debited
	Fee    Micros       `json:"fee"`    // kept from the amount
	Payout Micros       `json:"payout"` // paid to the trader
	Paid   bool         `json:"paid"`
	Tx     *common.Hash `json:"tx,omitempty"`
}

// CreditEvent is an event of an account's credit, in a credit deployment
// (the monitor's GET /accounts/{a}/credits). By Kind:
//   - grant: Amount of credit granted, which expires at Expires;
//   - expiry: Amount, what was unspent of a grant, taken back;
//   - close: positions in Market that cost Cost closed, or settled, for
//     Proceeds; Amount is the gains, 0 for a loss (see CreditTerms);
//   - withdrawal: Amount of gains withdrawn as withdrawal ID, Fee of it
//     kept; Paid, by Tx, once paid.
type CreditEvent struct {
	Time     time.Time    `json:"time"`
	Kind     string       `json:"kind"` // grant, expiry, close or withdrawal
	Amount   Micros       `json:"amount"`
	Expires  *time.Time   `json:"expires,omitempty"`
	Market   MarketID     `json:"market,omitempty"`
	Cost     Micros       `json:"cost,omitempty"`
	Proceeds Micros       `json:"proceeds,omitempty"`
	ID       uint64       `json:"id,omitempty"`
	Fee      Micros       `json:"fee,omitempty"`
	Paid     bool         `json:"paid,omitempty"`
	Tx       *common.Hash `json:"tx,omitempty"`
}

// The kinds of CreditEvent.
const (
	CreditGranted    = "grant"
	CreditExpired    = "expiry"
	CreditClosed     = "close"
	CreditWithdrawal = "withdrawal"
)

// Payout is what an account's position in a settled market was paid.
// Threshold and Close are a price market's prices.
type Payout struct {
	Time      time.Time `json:"time"`
	Market    MarketID  `json:"market"`
	Threshold string    `json:"threshold,omitempty"`
	Close     string    `json:"close,omitempty"`
	Outcome   string    `json:"outcome"`  // yes, no or void
	Position  Qty       `json:"position"` // > 0 YES, < 0 NO
	Cost      Micros    `json:"cost"`     // what the position had cost
	Amount    Micros    `json:"amount"`   // paid
	PnL       Micros    `json:"pnl"`      // amount − cost
}

// Placed is the outcome of an order: what of it filled, at which prices,
// rested on the book or was canceled, and why.
type Placed struct {
	Hash     common.Hash `json:"hash"`
	Filled   Qty         `json:"filled"`
	Rested   Qty         `json:"rested"`
	Canceled Qty         `json:"canceled"`
	Reason   string      `json:"reason,omitempty"` // of the cancel: ioc, fok, postOnly, selfTrade, maxCost
	Fee      Micros      `json:"fee"`
	Fills    []Lot       `json:"fills"`
}

// Batched is the outcome of a batch: one result per cancel and per
// order, in the request's order.
type Batched struct {
	Cancels []BatchResult `json:"cancels"`
	Orders  []BatchResult `json:"orders"`
}

// BatchResult is the outcome of one command of a batch. Status is what the
// command alone would have answered: 204 for a cancel done, 200 for an
// order placed, with Placed; otherwise an error status and Error.
type BatchResult struct {
	Status int     `json:"status"`
	Error  string  `json:"error,omitempty"`
	Placed *Placed `json:"placed,omitempty"`
}

// Canceled lists the orders a cancel-all canceled.
type Canceled struct {
	Canceled []common.Hash `json:"canceled"`
}

// The trading service's request bodies.

// PlaceRequest is the body of POST /orders.
type PlaceRequest struct {
	Order     sign.Order    `json:"order"`
	Signature hexutil.Bytes `json:"signature"`
}

// CancelRequest is the body of POST /orders/{hash}/cancel.
type CancelRequest struct {
	Signature hexutil.Bytes `json:"signature"`
}

// SignedCancel is a cancel of order Order, signed as for
// POST /orders/{hash}/cancel.
type SignedCancel struct {
	Order     common.Hash   `json:"order"`
	Signature hexutil.Bytes `json:"signature"`
}

// BatchRequest is the body of POST /orders/batch: cancels, then orders,
// applied in one step, each on its own (see MaxBatch).
type BatchRequest struct {
	Cancels []SignedCancel `json:"cancels"`
	Orders  []PlaceRequest `json:"orders"`
}

// MaxBatch is the most commands, cancels and orders together, in a batch.
const MaxBatch = 32

// CancelAllRequest is the body of POST /orders/cancel-all.
type CancelAllRequest struct {
	CancelAll sign.CancelAll `json:"cancelAll"`
	Signature hexutil.Bytes  `json:"signature"`
}

// WithdrawRequest is the body of POST /withdrawals.
type WithdrawRequest struct {
	Withdraw  sign.Withdraw `json:"withdraw"`
	Signature hexutil.Bytes `json:"signature"`
}

// DepositRequest is the body of POST /deposits: the transaction of a
// deposit into the vault, to credit it without waiting for the service to
// find it.
type DepositRequest struct {
	Tx common.Hash `json:"tx"`
}

// ErrorBody is the body of every refused request.
type ErrorBody struct {
	Error string `json:"error"`
}
