package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/ethereum/go-ethereum/crypto"
	"github.com/quantena/flow-go/client"
)

// FromEnv returns the config the environment variables set; each command
// checks for what it needs.
func FromEnv() (Config, error) {
	cfg := Config{
		Client: client.Config{
			Trading: strings.TrimSuffix(os.Getenv(EnvTradingURL), "/"),
			Monitor: strings.TrimSuffix(os.Getenv(EnvMonitorURL), "/"),
		},
		RPCURL: os.Getenv(EnvRPCURL),
	}
	if key := os.Getenv(EnvKey); key != "" {
		k, err := crypto.HexToECDSA(strings.TrimPrefix(key, "0x"))
		if err != nil {
			// the error could quote the key
			return Config{}, fmt.Errorf("%s: invalid private key", EnvKey)
		}
		cfg.Key = k
	}
	return cfg, nil
}
