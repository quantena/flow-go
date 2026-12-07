# flow-go

Go SDK and command line for flow.

- `github.com/quantena/flow-go`: the API's units and JSON forms
- `github.com/quantena/flow-go/sign`: EIP-712 signing of orders, cancels and withdrawals
- `github.com/quantena/flow-go/client`: the client

```go
c := client.New(client.Config{Trading: tradingURL, Monitor: monitorURL}, key)
info, err := c.Info(ctx)
placed, err := c.Place(ctx, client.Order{
	Market: flow.NewMarketID(info.Assets[0].Code, offset), // a price asset's: its window's start, Unix seconds
	Side:   flow.Buy, Price: 550, Qty: 10, TIF: flow.GTC,
})
```

`Batch` cancels orders and then places others in one step, so book
readers see a requote as one update; each command succeeds or fails on
its own.

## CLI

```sh
go install github.com/quantena/flow-go/cmd/flow@latest

export FLOW_TRADING_URL=<trading service>
export FLOW_MONITOR_URL=<monitor>
export FLOW_RPC_URL=<chain RPC, for deposits>
FLOW_KEY=<trader's private key, hex> flow <command>
```

```
flow [--json] <command>

info
markets [--settled] [--limit n] [--before cursor]
book <market>
account [address]
history trades|payouts|deposits|withdrawals [address] [--limit n] [--before cursor]

buy <market> <price> <qty> [--ioc | --fok] [--post-only] [--max-cost usd]
sell <market> <price> <qty> [--ioc | --fok] [--post-only] [--max-cost usd]
cancel <order hash>
cancel-all [market]
deposit <usd>
withdraw <usd>

watch markets | book <market> | trades <market> | account [address]
ticker
```

A market is `<asset>:<offset>`, the start of its window (Unix seconds for a price asset, game seconds for a score asset), such as `NHL_TB_MON_261202:900`; a price asset's is also `<asset>:now` or `<asset>:next`, such as `BTC:next`. Prices run from 0.001 to 0.999.

## License

Apache-2.0
