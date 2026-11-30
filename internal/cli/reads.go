package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
	flow "github.com/quantena/flow-go"
	"github.com/quantena/flow-go/client"
)

func runInfo(ctx context.Context, r *runner, args []string) error {
	if len(args) != 0 {
		return errUsage
	}
	info, err := r.c.Info(ctx)
	if err != nil {
		return err
	}
	var names []string
	for _, a := range info.Assets {
		names = append(names, a.Name)
	}
	return r.print(info, func(w io.Writer) {
		table(w,
			fmt.Sprintf("chain\t%d", info.ChainID),
			"vault\t"+info.Vault.Hex(),
			"token\t"+info.Token.Hex(),
			fmt.Sprintf("taker fee\t%d bps × p × (1 − p) per contract", info.FeeRateBps),
			"withdrawal fee\t"+usd(info.WithdrawalFee),
			"min payout\t"+usd(info.MinPayout),
			"assets\t"+strings.Join(names, ", "),
			fmt.Sprintf("slot\t%ds", info.SlotSecs),
		)
	})
}

func runMarkets(ctx context.Context, r *runner, args []string) error {
	fs := r.flags()
	settled := fs.Bool("settled", false, "")
	rg := rangeFlags(fs)
	if args, err := parse(fs, args); err != nil || len(args) != 0 {
		return errUsage
	}
	if *settled {
		p, err := r.c.Settled(ctx, *rg)
		if err != nil {
			return err
		}
		return r.print(p, func(w io.Writer) {
			r.markets(w, p.Items)
			next(w, p.Next)
		})
	}
	ms, err := r.c.Markets(ctx)
	if err != nil {
		return err
	}
	return r.print(ms, func(w io.Writer) { r.markets(w, ms) })
}

func (r *runner) markets(w io.Writer, ms []flow.Market) {
	now := r.now()
	rows := []string{"MARKET\tSLOT (UTC)\tSTATE\tTHRESHOLD\tCLOSE\tOUTCOME"}
	for _, m := range ms {
		state := "closed"
		switch {
		case m.Outcome != "":
			state = "settled"
		case m.Open && now.Before(m.Start):
			state = "ahead"
		case m.Open:
			state = "open"
		}
		rows = append(rows, fmt.Sprintf("%s\t%s\t%s\t%s\t%s\t%s", r.ref(m.ID), r.slot(m.ID), state, dash(m.Threshold), dash(m.Close), dash(m.Outcome)))
	}
	table(w, rows...)
}

func runBook(ctx context.Context, r *runner, args []string) error {
	if len(args) != 1 {
		return errUsage
	}
	m, err := r.parseMarket(args[0])
	if err != nil {
		return err
	}
	b, err := r.c.Book(ctx, m)
	if err != nil {
		return err
	}
	return r.print(b, func(w io.Writer) { r.printBook(w, b) })
}

// printBook writes the asks above the bids, best prices nearest.
func (r *runner) printBook(w io.Writer, b flow.Book) {
	rows := []string{"\tPRICE\tQTY"}
	for i := len(b.Asks) - 1; i >= 0; i-- {
		rows = append(rows, fmt.Sprintf("ask\t%s\t%d", price(b.Asks[i].Price), b.Asks[i].Qty))
	}
	for _, l := range b.Bids {
		rows = append(rows, fmt.Sprintf("bid\t%s\t%d", price(l.Price), l.Qty))
	}
	table(w, rows...)
}

func runAccount(ctx context.Context, r *runner, args []string) error {
	a, err := r.address(args)
	if err != nil {
		return err
	}
	acct, err := r.c.Account(ctx, a)
	if err != nil {
		return err
	}
	if r.json {
		return r.print(acct, nil)
	}
	mids := make(map[flow.MarketID]flow.Tick)
	for _, p := range acct.Positions {
		b, err := r.c.Book(ctx, p.Market)
		if err != nil {
			return err
		}
		if len(b.Bids) > 0 && len(b.Asks) > 0 {
			mids[p.Market] = (b.Bids[0].Price + b.Asks[0].Price) / 2
		}
	}
	r.printAccount(r.out, acct, mids)
	return nil
}

// printAccount writes a, valuing each position at its market's mid, if
// mids has one.
func (r *runner) printAccount(w io.Writer, a flow.Account, mids map[flow.MarketID]flow.Tick) {
	table(w,
		"address\t"+a.Address.Hex(),
		"cash\t"+usd(a.Cash),
		"locked\t"+usd(a.Locked),
		"available\t"+usd(a.Available),
		"withdrawable\t"+usd(a.Withdrawable),
	)
	if len(a.Positions) > 0 {
		fmt.Fprintln(w)
		rows := []string{"MARKET\tSLOT (UTC)\tPOSITION\tCOST\tAVG\tMID\tPNL AT MID"}
		for _, p := range a.Positions {
			n := max(p.Qty, -p.Qty)
			mid, pnl := "-", "-"
			if m, ok := mids[p.Market]; ok {
				// the value of the side held: YES at m, NO at 1 − m
				v := flow.Micros(n) * flow.Micros(m) * 1000
				if p.Qty < 0 {
					v = flow.Micros(n)*flow.USD - v
				}
				mid, pnl = price(m), usd(v-p.Cost)
			}
			rows = append(rows, fmt.Sprintf("%s\t%s\t%s\t%s\t%s\t%s\t%s", r.ref(p.Market), r.slot(p.Market), position(p.Qty),
				usd(p.Cost), usd(p.Cost/flow.Micros(n)), mid, pnl))
		}
		table(w, rows...)
	}
	if len(a.Orders) > 0 {
		fmt.Fprintln(w)
		rows := []string{"ORDER\tMARKET\tSIDE\tPRICE\tQTY"}
		for _, o := range a.Orders {
			rows = append(rows, fmt.Sprintf("%s\t%s\t%s\t%s\t%d", o.Hash.Hex(), r.ref(o.Market), side(o.Side), price(o.Price), o.Qty))
		}
		table(w, rows...)
	}
	if len(a.Withdrawals) > 0 {
		fmt.Fprintln(w)
		rows := []string{"WITHDRAWAL\tAMOUNT\tFEE\tPAYOUT"}
		for _, x := range a.Withdrawals {
			rows = append(rows, fmt.Sprintf("%d\t%s\t%s\t%s", x.ID, usd(x.Amount), usd(x.Fee), usd(x.Payout)))
		}
		table(w, rows...)
	}
}

func runHistory(ctx context.Context, r *runner, args []string) error {
	fs := r.flags()
	rg := rangeFlags(fs)
	args, err := parse(fs, args)
	if err != nil || len(args) == 0 {
		return errUsage
	}
	a, err := r.address(args[1:])
	if err != nil {
		return err
	}
	switch args[0] {
	case "trades":
		p, err := r.c.Trades(ctx, a, *rg)
		if err != nil {
			return err
		}
		return r.print(p, func(w io.Writer) {
			rows := []string{"TIME (UTC)\tMARKET\tSIDE\tPRICE\tQTY\tROLE\tFEE\tPNL"}
			for _, t := range p.Items {
				rows = append(rows, fmt.Sprintf("%s\t%s\t%s\t%s\t%d\t%s\t%s\t%s", stamp(t.Time), r.ref(t.Market), side(t.Side), price(t.Price), t.Qty, t.Role, usd(t.Fee), usd(t.PnL)))
			}
			table(w, rows...)
			next(w, p.Next)
		})
	case "payouts":
		p, err := r.c.Payouts(ctx, a, *rg)
		if err != nil {
			return err
		}
		return r.print(p, func(w io.Writer) {
			rows := []string{"TIME (UTC)\tMARKET\tOUTCOME\tPOSITION\tCOST\tPAID\tPNL"}
			for _, x := range p.Items {
				rows = append(rows, fmt.Sprintf("%s\t%s\t%s\t%s\t%s\t%s\t%s", stamp(x.Time), r.ref(x.Market), x.Outcome, position(x.Position), usd(x.Cost), usd(x.Amount), usd(x.PnL)))
			}
			table(w, rows...)
			next(w, p.Next)
		})
	case "deposits":
		p, err := r.c.Deposits(ctx, a, *rg)
		if err != nil {
			return err
		}
		return r.print(p, func(w io.Writer) {
			rows := []string{"TIME (UTC)\tID\tAMOUNT\tTX\tNOTE"}
			for _, d := range p.Items {
				note := ""
				if d.Removed {
					note = "removed (reorg)"
				}
				rows = append(rows, fmt.Sprintf("%s\t%d\t%s\t%s\t%s", stamp(d.Time), d.ID, usd(d.Amount), d.Tx.Hex(), note))
			}
			table(w, rows...)
			next(w, p.Next)
		})
	case "withdrawals":
		p, err := r.c.Withdrawals(ctx, a, *rg)
		if err != nil {
			return err
		}
		return r.print(p, func(w io.Writer) {
			rows := []string{"TIME (UTC)\tID\tAMOUNT\tPAYOUT\tSTATE\tTX"}
			for _, x := range p.Items {
				state, tx := "requested", ""
				if x.Paid {
					state, tx = "paid", x.Tx.Hex()
				}
				rows = append(rows, fmt.Sprintf("%s\t%d\t%s\t%s\t%s\t%s", stamp(x.Time), x.ID, usd(x.Amount), usd(x.Payout), state, tx))
			}
			table(w, rows...)
			next(w, p.Next)
		})
	}
	return errUsage
}

// address returns the address args name, if any, else the trader's.
func (r *runner) address(args []string) (common.Address, error) {
	switch len(args) {
	case 0:
		if r.cfg.Key == nil {
			return common.Address{}, fmt.Errorf("give an address, or set the trader's key")
		}
		return r.c.Address(), nil
	case 1:
		return parseAddress(args[0])
	}
	return common.Address{}, errUsage
}

func rangeFlags(fs *flag.FlagSet) *client.Range {
	var rg client.Range
	fs.StringVar(&rg.Before, "before", "", "")
	fs.IntVar(&rg.Limit, "limit", 0, "")
	return &rg
}

// next writes the cursor of the next page, if any.
func next(w io.Writer, cursor string) {
	if cursor != "" {
		fmt.Fprintf(w, "\nmore: --before %s\n", cursor)
	}
}

func stamp(t time.Time) string {
	return t.UTC().Format("Jan 02 15:04:05")
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
