# flow-go

Go SDK and command line for flow.

- `github.com/quantena/flow-go`: the API's units and JSON forms
- `github.com/quantena/flow-go/sign`: EIP-712 signing of orders, cancels and withdrawals
- `github.com/quantena/flow-go/client`: the client

```go
c := client.New(client.Config{Trading: tradingURL, Monitor: monitorURL}, key)
info, err := c.Info(ctx)
placed, err := c.Place(ctx, client.Order{
	Market: flow.NewMarketID(info.Assets[0].Code, start),
	Side:   flow.Buy, Price: 550, Qty: 10, TIF: flow.GTC,
})
```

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

A market is `<asset>:now`, `<asset>:next` or `<asset>:<start>`, such as `btc:next`; prices run from 0.001 to 0.999.

## License

Apache-2.0
