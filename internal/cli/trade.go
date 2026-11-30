package cli

import (
	"context"
	"fmt"
	"io"
	"strconv"

	"github.com/ethereum/go-ethereum/ethclient"
	flow "github.com/quantena/flow-go"
	"github.com/quantena/flow-go/client"
)

func runOrder(ctx context.Context, r *runner, args []string) error {
	fs := r.flags()
	ioc := fs.Bool("ioc", false, "")
	fok := fs.Bool("fok", false, "")
	postOnly := fs.Bool("post-only", false, "")
	maxCost := fs.String("max-cost", "", "")
	args, err := parse(fs, args)
	if err != nil || len(args) != 3 || *ioc && *fok {
		return errUsage
	}
	o := client.Order{Side: flow.Buy, TIF: flow.GTC, PostOnly: *postOnly}
	if r.name == "sell" {
		o.Side = flow.Sell
	}
	switch {
	case *ioc:
		o.TIF = flow.IOC
	case *fok:
		o.TIF = flow.FOK
	}
	if o.Market, err = r.parseMarket(args[0]); err != nil {
		return err
	}
	if o.Price, err = parsePrice(args[1]); err != nil {
		return err
	}
	qty, err := strconv.ParseInt(args[2], 10, 64)
	if err != nil || qty <= 0 {
		return fmt.Errorf("quantity %q: want a positive number of contracts", args[2])
	}
	o.Qty = flow.Qty(qty)
	if *maxCost != "" {
		if o.MaxCost, err = parseUSD(*maxCost); err != nil {
			return err
		}
	}
	p, err := r.c.Place(ctx, o)
	if err != nil {
		return err
	}
	return r.print(p, func(w io.Writer) {
		fmt.Fprintf(w, "order %s\n", p.Hash.Hex())
		fmt.Fprintf(w, "filled %d, rested %d, canceled %d", p.Filled, p.Rested, p.Canceled)
		if p.Reason != "" {
			fmt.Fprintf(w, " (%s)", p.Reason)
		}
		fmt.Fprintln(w)
		for _, f := range p.Fills {
			fmt.Fprintf(w, "  %d @ %s\n", f.Qty, price(f.Price))
		}
		if p.Fee > 0 {
			fmt.Fprintf(w, "fee %s\n", usd(p.Fee))
		}
	})
}

func runCancel(ctx context.Context, r *runner, args []string) error {
	if len(args) != 1 {
		return errUsage
	}
	h, err := parseHash(args[0])
	if err != nil {
		return err
	}
	if err := r.c.Cancel(ctx, h); err != nil {
		return err
	}
	return r.print(map[string]string{"canceled": h.Hex()}, func(w io.Writer) {
		fmt.Fprintln(w, "canceled", h.Hex())
	})
}

func runCancelAll(ctx context.Context, r *runner, args []string) error {
	var m flow.MarketID
	switch len(args) {
	case 0:
	case 1:
		var err error
		if m, err = r.parseMarket(args[0]); err != nil {
			return err
		}
	default:
		return errUsage
	}
	hs, err := r.c.CancelAll(ctx, m)
	if err != nil {
		return err
	}
	return r.print(hs, func(w io.Writer) {
		fmt.Fprintf(w, "canceled %d orders\n", len(hs))
		for _, h := range hs {
			fmt.Fprintln(w, " ", h.Hex())
		}
	})
}

func runDeposit(ctx context.Context, r *runner, args []string) error {
	if len(args) != 1 {
		return errUsage
	}
	amount, err := parseUSD(args[0])
	if err != nil {
		return err
	}
	ch, err := ethclient.DialContext(ctx, r.cfg.RPCURL)
	if err != nil {
		return fmt.Errorf("dial rpc: %w", err)
	}
	defer ch.Close()
	if !r.json {
		fmt.Fprintf(r.out, "depositing %s from %s; waiting for the transactions to be mined\n", usd(amount), r.c.Address().Hex())
	}
	tx, err := r.c.Deposit(ctx, ch, amount)
	if err != nil {
		return err
	}
	return r.print(map[string]string{"tx": tx.Hex()}, func(w io.Writer) {
		fmt.Fprintf(w, "deposited in %s; credited once confirmed\n", tx.Hex())
	})
}

func runWithdraw(ctx context.Context, r *runner, args []string) error {
	if len(args) != 1 {
		return errUsage
	}
	amount, err := parseUSD(args[0])
	if err != nil {
		return err
	}
	wd, err := r.c.Withdraw(ctx, amount)
	if err != nil {
		return err
	}
	return r.print(wd, func(w io.Writer) {
		fmt.Fprintf(w, "withdrawal %d: %s debited, fee %s, %s to be paid to %s\n", wd.ID, usd(wd.Amount), usd(wd.Fee), usd(wd.Payout), r.c.Address().Hex())
	})
}
