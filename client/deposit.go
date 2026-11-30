package client

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	flow "github.com/quantena/flow-go"
)

const erc20ABI = `[
{"type":"function","name":"allowance","stateMutability":"view","inputs":[{"name":"owner","type":"address"},{"name":"spender","type":"address"}],"outputs":[{"name":"","type":"uint256"}]},
{"type":"function","name":"approve","stateMutability":"nonpayable","inputs":[{"name":"spender","type":"address"},{"name":"amount","type":"uint256"}],"outputs":[{"name":"","type":"bool"}]}]`

const vaultABI = `[
{"type":"function","name":"deposit","stateMutability":"nonpayable","inputs":[{"name":"amount","type":"uint256"}],"outputs":[]}]`

var (
	errReverted = errors.New("transaction reverted")
	errAmount   = errors.New("amount must be positive")
)

// Chain is what a deposit needs of a node: an ethclient.Client, or a
// simulated chain in tests.
type Chain interface {
	bind.ContractBackend
	bind.DeployBackend
}

// Deposit deposits amount of the vault's token, whose units are µUSD, from
// the trader's address into the vault over ch, approving the vault to take
// it first if need be, and tells the trading service. It returns the
// deposit's transaction once mined; the deposit is credited once it has
// the confirmations the service waits for.
func (c *Client) Deposit(ctx context.Context, ch Chain, amount flow.Micros) (common.Hash, error) {
	if c.key == nil {
		return common.Hash{}, ErrNoKey
	}
	if amount <= 0 {
		return common.Hash{}, errAmount
	}
	info, err := c.Info(ctx)
	if err != nil {
		return common.Hash{}, err
	}
	opts, err := bind.NewKeyedTransactorWithChainID(c.key, new(big.Int).SetUint64(info.ChainID))
	if err != nil {
		return common.Hash{}, err
	}
	opts.Context = ctx
	token := bind.NewBoundContract(info.Token, mustABI(erc20ABI), ch, ch, ch)
	amt := big.NewInt(int64(amount))

	var out []any
	if err := token.Call(&bind.CallOpts{Context: ctx}, &out, "allowance", c.addr, info.Vault); err != nil {
		return common.Hash{}, fmt.Errorf("read allowance: %w", err)
	}
	if allowed := out[0].(*big.Int); allowed.Cmp(amt) < 0 {
		tx, err := token.Transact(opts, "approve", info.Vault, amt)
		if err != nil {
			return common.Hash{}, fmt.Errorf("approve: %w", err)
		}
		if err := mined(ctx, ch, tx); err != nil {
			return common.Hash{}, fmt.Errorf("approve: %w", err)
		}
	}
	v := bind.NewBoundContract(info.Vault, mustABI(vaultABI), ch, ch, ch)
	tx, err := v.Transact(opts, "deposit", amt)
	if err != nil {
		return common.Hash{}, fmt.Errorf("deposit: %w", err)
	}
	if err := mined(ctx, ch, tx); err != nil {
		return tx.Hash(), fmt.Errorf("deposit: %w", err)
	}
	body := flow.DepositRequest{Tx: tx.Hash()}
	if err := c.call(ctx, http.MethodPost, c.cfg.Trading, "/deposits", body, nil); err != nil {
		// the deposit is made: the service finds it on its own
		return tx.Hash(), fmt.Errorf("tell the trading service: %w", err)
	}
	return tx.Hash(), nil
}

// mined waits for tx to be mined, and checks it succeeded.
func mined(ctx context.Context, ch Chain, tx *types.Transaction) error {
	r, err := bind.WaitMined(ctx, ch, tx)
	if err != nil {
		return err
	}
	if r.Status != types.ReceiptStatusSuccessful {
		return fmt.Errorf("%w: %s", errReverted, tx.Hash())
	}
	return nil
}

// mustABI parses one of the ABIs above.
func mustABI(s string) abi.ABI {
	a, err := abi.JSON(strings.NewReader(s))
	if err != nil {
		panic(err)
	}
	return a
}
