# spendgate

A local Cosmos SDK chain (Cosmos SDK v0.55.0, address prefix `spend`) built to hold an on-chain spending-limits module for AI agents: an owner grants an agent a per-payment cap, a daily cap that resets at 00:00 UTC and a recipient allowlist, and the chain enforces them on every payment.

## The spendlimit module

An owner sets a policy for an agent. The agent can then pay from the owner's account, but only to recipients on the allowlist, only up to the per-payment cap, and only up to the daily cap. The daily total resets at 00:00 UTC, measured by block time (block time / 86400). A policy can carry an expiry in unix seconds (0 means never); from that second on, spends are rejected. Setting a new policy replaces the old one and resets the day's total. The owner can revoke it at any time.

Compared with the Cosmos SDK authz SendAuthorization, which gives a single total limit that only counts down, spendlimit adds a cap on each payment and a daily cap that resets at 00:00 UTC by block time. The expiry and the allowlist sit in the same policy, so one transaction sets all the rules and one query shows what is left for today.

Every rule is checked before any funds move. If the bank transfer itself fails, for example because the owner's balance is too low, nothing is recorded.

Blocked addresses, such as module accounts, can't be put on an allowlist and can't be paid through a policy.

Policies are saved in genesis export and loaded again on import.

Demo commands, with ALICE, AGENT and SHOP set to the accounts' addresses and EXPIRES set to a unix time in the future:

    ./spendgated tx spendlimit set-policy $AGENT 1000stake 2500stake $SHOP $EXPIRES --from alice --chain-id spendgate-local --keyring-backend test --home $H
    ./spendgated q spendlimit policy $ALICE $AGENT --home $H
    ./spendgated q spendlimit remaining $ALICE $AGENT --home $H
    ./spendgated tx spendlimit spend $ALICE $SHOP 1000stake --from agent --chain-id spendgate-local --keyring-backend test --home $H
    ./spendgated tx spendlimit revoke-policy $AGENT --from alice --chain-id spendgate-local --keyring-backend test --home $H

The agent signs spends, so it needs an account on chain and enough stake for fees.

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
