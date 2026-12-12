# spendgate

A local Cosmos SDK chain (Cosmos SDK v0.55.0, address prefix `spend`) built to hold an on-chain spending-limits module for AI agents: an owner grants an agent a per-payment cap, a daily cap that resets at 00:00 UTC and a recipient allowlist, and the chain enforces them on every payment.

This version is the base chain. The spendlimit module is the next step.

## Build

    go build -ldflags "-X github.com/cosmos/cosmos-sdk/version.Name=spendgate -X github.com/cosmos/cosmos-sdk/version.AppName=spendgated -X github.com/cosmos/cosmos-sdk/version.Version=0.1.0" -o spendgated ./cmd/spendgated

## Run a local node

    H=./node-home
    ./spendgated init node --chain-id spendgate-local --home $H
    ./spendgated keys add alice --keyring-backend test --home $H
    ./spendgated genesis add-genesis-account alice 100000000stake --keyring-backend test --home $H
    ./spendgated genesis gentx alice 50000000stake --chain-id spendgate-local --keyring-backend test --home $H
    ./spendgated genesis collect-gentxs --home $H
    ./spendgated start --home $H --minimum-gas-prices 0stake

The test keyring stores keys unencrypted. Use it only on a local chain.

## Changes to the Ignite scaffold

Scaffolded with Ignite v30.0.0-rc.2. The template's unpinned tools no longer resolve, so buf and quic-go are pinned, golangci-lint is removed, and unused imports were cleaned with goimports. PINNED.md lists each change and the error it fixes. The chain is run with spendgated directly, not with `ignite chain serve`.

## Status

Local prototype, local chains only. Not audited.

## Author

Ian Staley. MIT License.
