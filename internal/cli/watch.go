package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	flow "github.com/quantena/flow-go"
)

// runWatch follows a topic of the feed until interrupted.
func runWatch(ctx context.Context, r *runner, args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	req := flow.Request{Channel: flow.Channel(args[0])}
	switch req.Channel {
	case flow.ChannelMarkets:
		if len(args) != 1 {
			return errUsage
		}
	case flow.ChannelBook, flow.ChannelTrades:
		if len(args) != 2 {
			return errUsage
		}
		m, err := r.parseMarket(args[1])
		if err != nil {
			return err
		}
		req.Market = m
	case flow.ChannelAccount:
		a, err := r.address(args[1:])
		if err != nil {
			return err
		}
		req.Address = a
	default:
		return errUsage
	}
	f, err := r.c.Feed(ctx)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := f.Subscribe(ctx, req); err != nil {
		return err
	}
	for {
		msg, err := f.Read(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return err
		}
		if e, ok := msg.(*flow.ErrorMsg); ok {
			return errors.New(e.Error)
		}
		if err := r.line(msg, func(w io.Writer) { r.feedLine(w, msg) }); err != nil {
			return err
		}
	}
}

// line writes v as one line of JSON with --json; otherwise it calls human.
func (r *runner) line(v any, human func(w io.Writer)) error {
	if r.json {
		return json.NewEncoder(r.out).Encode(v)
	}
	human(r.out)
	return nil
}

func (r *runner) feedLine(w io.Writer, msg any) {
	switch m := msg.(type) {
	case *flow.MarketsMsg:
		fmt.Fprintf(w, "markets (seq %d)\n", m.Seq)
		r.markets(w, m.Markets)
	case *flow.SettledMsg:
		if p := m.Market.Price; p != nil {
			fmt.Fprintf(w, "settled %s: %s (threshold %s, close %s)\n", r.ref(m.Market.ID), m.Market.Outcome, p.Threshold, p.Close)
		} else {
			fmt.Fprintf(w, "settled %s: %s\n", r.ref(m.Market.ID), m.Market.Outcome)
		}
	case *flow.BookMsg:
		fmt.Fprintf(w, "book %s (seq %d)\n", r.ref(m.Market), m.Seq)
		r.printBook(w, m.Book)
	case *flow.LevelsMsg:
		var ls []string
		for _, l := range m.Levels {
			name := "bid"
			if l.Side == flow.Sell {
				name = "ask"
			}
			ls = append(ls, fmt.Sprintf("%s %s × %d", name, price(l.Price), l.Qty))
		}
		fmt.Fprintf(w, "levels %s: %s\n", r.ref(m.Market), strings.Join(ls, ", "))
	case *flow.TradeMsg:
		fmt.Fprintf(w, "%s trade %s: %s %d @ %s\n", stamp(m.Time), r.ref(m.Market), side(m.Side), m.Qty, price(m.Price))
	case *flow.AccountMsg:
		a := m.Account
		fmt.Fprintf(w, "account (seq %d): cash %s, available %s, %d positions, %d orders\n", m.Seq, usd(a.Cash), usd(a.Available), len(a.Positions), len(a.Orders))
	case *flow.FillMsg:
		fmt.Fprintf(w, "%s fill %s: %s %d @ %s as %s, fee %s\n", stamp(m.Time), r.ref(m.Market), side(m.Side), m.Qty, price(m.Price), m.Role, usd(m.Fee))
	}
}

// runTicker follows the index prices and the markets' touches until
// interrupted.
func runTicker(ctx context.Context, r *runner, args []string) error {
	if len(args) != 0 {
		return errUsage
	}
	tk, err := r.c.Ticker(ctx)
	if err != nil {
		return err
	}
	defer tk.Close()
	for {
		ev, err := tk.Read()
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return err
		}
		if err := r.line(ev, func(w io.Writer) { r.tickerLine(w, ev) }); err != nil {
			return err
		}
	}
}

func (r *runner) tickerLine(w io.Writer, ev any) {
	tick := func(p *flow.Tick) string {
		if p == nil {
			return "-"
		}
		return price(*p)
	}
	switch e := ev.(type) {
	case flow.PriceEvent:
		p := "none"
		if e.Price != nil {
			p = *e.Price
		}
		fmt.Fprintf(w, "%s price %s %s\n", stamp(e.Time), e.Asset, p)
	case flow.TouchEvent:
		fmt.Fprintf(w, "%s touch %s %s / %s\n", stamp(e.Time), r.ref(e.Market), tick(e.Bid), tick(e.Ask))
	}
}
