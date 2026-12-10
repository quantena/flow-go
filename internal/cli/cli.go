// Package cli is flow's command line: the reads, the trader's commands,
// deposits and withdrawals, and the live feed, over package client.
package cli

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	flow "github.com/quantena/flow-go"
	"github.com/quantena/flow-go/client"
)

const usage = `usage: flow [--json] <command> [arguments]

reads
  info                                   chain, vault and fees
  markets [--settled] [--limit n] [--before cursor]
  book <market>
  account [address]                      yours by default
  history trades|payouts|deposits|withdrawals|credits [address] [--limit n] [--before cursor]

trading (FLOW_KEY)
  buy <market> <price> <qty> [--ioc | --fok] [--post-only] [--max-cost usd]
  sell <market> <price> <qty> [--ioc | --fok] [--post-only] [--max-cost usd]
  cancel <order hash>
  cancel-all [market]                    every market by default
  deposit <usd>                          on chain (FLOW_RPC_URL)
  withdraw <usd>                         the withdrawal fee is kept from it

streams
  watch markets | book <market> | trades <market> | account [address]
  ticker                                 index prices and best bid / ask

A market is <asset>:<offset>, the start of its window (Unix seconds for a
price asset, game seconds for a score asset), such as ETH:1800000000 or
NHL_TB_MON_261202:900; a price asset's is also <asset>:now or <asset>:next,
such as BTC:next. Prices are in USD, 0.001 to 0.999; quantities in
contracts. --json prints the API's JSON instead.`

// The environment variables the command reads.
const (
	EnvTradingURL = "FLOW_TRADING_URL"
	EnvMonitorURL = "FLOW_MONITOR_URL"
	EnvKey        = "FLOW_KEY" // the trader's private key, hex
	EnvRPCURL     = "FLOW_RPC_URL"
)

// Config is what the commands need: each only checks for what it uses.
type Config struct {
	Client client.Config
	Key    *ecdsa.PrivateKey
	RPCURL string
}

// needs is what a command uses of the config.
type needs uint8

// Every command needs the trading service, for the assets: their names,
// kinds and window lengths.
const (
	needTrading needs = 1 << iota
	needMonitor
	needKey
	needRPC
)

type command struct {
	needs needs
	run   func(ctx context.Context, r *runner, args []string) error
}

var commands = map[string]command{
	"info":       {0, runInfo},
	"markets":    {needMonitor, runMarkets},
	"book":       {needMonitor, runBook},
	"account":    {needMonitor, runAccount},
	"history":    {needMonitor, runHistory},
	"buy":        {needKey, runOrder},
	"sell":       {needKey, runOrder},
	"cancel":     {needKey, runCancel},
	"cancel-all": {needKey, runCancelAll},
	"deposit":    {needKey | needRPC, runDeposit},
	"withdraw":   {needMonitor | needKey, runWithdraw},
	"watch":      {needMonitor, runWatch},
	"ticker":     {needMonitor, runTicker},
}

// errUsage asks for the usage to be shown.
var errUsage = errors.New("usage")

// runner carries a command's client and output.
type runner struct {
	cfg  Config
	c    *client.Client
	out  io.Writer
	json bool
	now  func() time.Time
	name string // the command's

	assets map[flow.Asset]flow.AssetInfo // from Info
}

// Run runs the command args with cfg, writing to out.
func Run(ctx context.Context, cfg Config, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("flow", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	asJSON := fs.Bool("json", false, "")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("%w\n\n%s", err, usage)
	}
	args = fs.Args()
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprintln(out, usage)
		return nil
	}
	cmd, ok := commands[args[0]]
	if !ok {
		return fmt.Errorf("unknown command %q\n\n%s", args[0], usage)
	}
	if err := check(cfg, cmd.needs|needTrading); err != nil {
		return err
	}
	r := &runner{cfg: cfg, c: client.New(cfg.Client, cfg.Key), out: out, json: *asJSON, now: time.Now, name: args[0]}
	info, err := r.c.Info(ctx)
	if err != nil {
		return err
	}
	r.assets = make(map[flow.Asset]flow.AssetInfo, len(info.Assets))
	for _, a := range info.Assets {
		if a.WindowSecs <= 0 {
			return fmt.Errorf("the trading service at %s gave asset %s no window length", cfg.Client.Trading, a.Name)
		}
		r.assets[a.Code] = a
	}
	err = cmd.run(ctx, r, args[1:])
	if errors.Is(err, errUsage) {
		return fmt.Errorf("%s: wrong arguments\n\n%s", args[0], usage)
	}
	return err
}

// check checks the config has what a command needs.
func check(cfg Config, n needs) error {
	var missing []string
	for _, m := range []struct {
		need needs
		set  bool
		key  string
	}{
		{needTrading, cfg.Client.Trading != "", EnvTradingURL},
		{needMonitor, cfg.Client.Monitor != "", EnvMonitorURL},
		{needKey, cfg.Key != nil, EnvKey},
		{needRPC, cfg.RPCURL != "", EnvRPCURL},
	} {
		if n&m.need != 0 && !m.set {
			missing = append(missing, m.key)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("not set: %s", strings.Join(missing, ", "))
	}
	return nil
}

// parse parses a command's flags, which may come before, between or after
// its arguments, and returns the arguments.
func parse(fs *flag.FlagSet, args []string) ([]string, error) {
	fs.SetOutput(io.Discard)
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return pos, nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

// flags returns a flag set for the command.
func (r *runner) flags() *flag.FlagSet {
	return flag.NewFlagSet(r.name, flag.ContinueOnError)
}

// print writes v as JSON with --json; otherwise it calls human.
func (r *runner) print(v any, human func(w io.Writer)) error {
	if r.json {
		e := json.NewEncoder(r.out)
		e.SetIndent("", "  ")
		return e.Encode(v)
	}
	human(r.out)
	return nil
}

// table writes rows of tab-separated cells, aligned.
func table(w io.Writer, rows ...string) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, row := range rows {
		fmt.Fprintln(tw, row)
	}
	tw.Flush()
}
