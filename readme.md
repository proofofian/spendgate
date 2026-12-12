# spendgate

A local Cosmos SDK chain with a module that puts spending limits on AI agents. An owner grants an agent a policy: a cap on each payment, a daily cap that resets at 00:00 UTC, a list of allowed recipients and an expiry. The agent can then pay from the owner's account, and the chain checks every rule before any funds move.

Cosmos SDK v0.55.0, address prefix `spend`. Local prototype, not audited.

## Architecture

spendgate is its own layer 1 chain. CometBFT handles networking and consensus, and passes each block to the application over ABCI. The application is a Cosmos SDK app built from the standard modules plus one custom module, `x/spendlimit`.

```mermaid
flowchart TB
    subgraph Clients
        CLI["spendgated CLI<br/>autocli commands"]
        API["gRPC, and REST<br/>if enabled in app.toml"]
    end
    subgraph Node["spendgated node"]
        subgraph CMT["CometBFT"]
            P2P["P2P and mempool"]
            CONS["Consensus<br/>orders and finalizes blocks"]
        end
        ABCI["ABCI"]
        subgraph App["Cosmos SDK application"]
            BASE["BaseApp<br/>ante handler: signatures and fees<br/>message and query routers"]
            subgraph Std["Standard modules"]
                AUTH["auth"]
                BANK["bank"]
                AUTHZ["authz, feegrant,<br/>vesting"]
                STAKE["staking, distribution,<br/>mint, slashing"]
                GOV["gov, upgrade, evidence,<br/>consensus, epochs"]
                IBC["IBC transfer and ICA"]
            end
            SL["spendlimit<br/>custom module"]
        end
        STORE[("Multistore<br/>IAVL, one store per module")]
    end
    CLI --> P2P
    API --> BASE
    P2P --> CONS
    CONS --> ABCI
    ABCI --> BASE
    BASE --> SL
    BASE --> Std
    SL -- "SendCoins, BlockedAddr" --> BANK
    SL --> STORE
    Std --> STORE
```

Inside the module, messages and queries go through the keeper, which keeps one policy per owner and agent pair and asks the bank module to move the coins:

```mermaid
flowchart LR
    subgraph Tx["Messages"]
        SET["MsgSetPolicy<br/>signed by owner"]
        REV["MsgRevokePolicy<br/>signed by owner"]
        SPEND["MsgSpend<br/>signed by agent"]
    end
    subgraph Q["Queries"]
        QP["policy"]
        QR["remaining"]
    end
    subgraph SLM["x/spendlimit"]
        MS["Msg server"]
        QS["Query server"]
        K["Keeper<br/>policy rules"]
        POL[("Policies<br/>key: owner, agent")]
        GEN["Genesis<br/>import and export"]
    end
    BANK["bank keeper"]
    EV["Events<br/>policy_set, policy_revoked,<br/>spend_allowed"]
    SET --> MS
    REV --> MS
    SPEND --> MS
    QP --> QS
    QR --> QS
    MS --> K
    QS --> K
    K <--> POL
    GEN <--> POL
    K -- "SendCoins owner to recipient" --> BANK
    K -- "BlockedAddr check" --> BANK
    K --> EV
```

## How a spend is checked

```mermaid
flowchart TD
    A[Agent sends MsgSpend<br/>owner, recipient, amount] --> B{Policy exists for<br/>owner and agent?}
    B -- no --> X1[Rejected: no policy<br/>code 1102]
    B -- yes --> C{Expired?<br/>block time >= expires_at}
    C -- yes --> X2[Rejected: policy expired<br/>code 1103]
    C -- no --> D{Recipient on allowlist<br/>and not a blocked address?}
    D -- no --> X3[Rejected: not allowlisted 1104<br/>or blocked recipient 1110]
    D -- yes --> E{Same denom as the caps?}
    E -- no --> X4[Rejected: wrong denom<br/>code 1105]
    E -- yes --> F{Amount <= per-payment cap?}
    F -- no --> X5[Rejected: over per-payment cap<br/>code 1106]
    F -- yes --> G[New UTC day?<br/>reset spent today to 0]
    G --> H{Spent today + amount<br/><= daily cap?}
    H -- no --> X6[Rejected: over daily cap<br/>code 1107]
    H -- yes --> I[Record spent today<br/>and send from owner to recipient]
    I --> J{Bank send succeeds?}
    J -- no --> X7[Transaction fails<br/>nothing is recorded]
    J -- yes --> K[Paid. Event spend_allowed]
```

## Who does what

```mermaid
sequenceDiagram
    participant O as Owner
    participant C as spendgate chain
    participant A as Agent
    participant S as Shop
    O->>C: set-policy (agent, 1000 per payment, 2500 per day, [shop], expiry)
    A->>C: spend 1000 from owner to shop
    C->>S: 1000stake from the owner's account
    A->>C: spend 1500 to shop
    C-->>A: rejected, over the per-payment cap
    O->>C: revoke-policy (agent)
    A->>C: spend 100 to shop
    C-->>A: rejected, no policy
```

The agent never holds the owner's funds. It signs spend messages, and the module moves coins from the owner's account only when the policy allows it.

## What it adds over authz

The Cosmos SDK authz module already lets an owner grant a `SendAuthorization` with a total spend limit, an allowlist and an expiry. Its limit only counts down: once it is used up, the grant is gone. spendgate adds two things an agent budget needs:

- a cap on each payment, so one bad decision cannot drain the day's budget
- a daily cap that resets at 00:00 UTC by block time, so the agent can keep working day after day under the same policy

The expiry and the allowlist sit in the same policy, so one transaction sets every rule and one query shows what is left for today.

## Try it locally

You need Go 1.26.7 or later. The test keyring stores keys unencrypted, so use it only on a local chain.

Build the binary:

```bash
go build -ldflags "-X github.com/cosmos/cosmos-sdk/version.Name=spendgate \
  -X github.com/cosmos/cosmos-sdk/version.AppName=spendgated \
  -X github.com/cosmos/cosmos-sdk/version.Version=0.1.0" \
  -o spendgated ./cmd/spendgated
```

Set up a one-validator chain with three accounts. Alice is the owner, agent is the AI agent and shop is the merchant:

```bash
H=./node-home
K="--keyring-backend test --home $H"
./spendgated init node --chain-id spendgate-local --home $H
for name in alice agent shop; do ./spendgated keys add $name $K --no-backup > /dev/null; done
./spendgated genesis add-genesis-account alice 100000000stake $K
./spendgated genesis gentx alice 50000000stake --chain-id spendgate-local $K
./spendgated genesis collect-gentxs --home $H
```

Start the node in a second terminal and leave it running:

```bash
./spendgated start --home $H --minimum-gas-prices 0stake
```

Back in the first terminal, look up the addresses and give the agent an account on chain (it signs its own transactions):

```bash
ALICE=$(./spendgated keys show alice -a $K)
AGENT=$(./spendgated keys show agent -a $K)
SHOP=$(./spendgated keys show shop -a $K)
TX="--chain-id spendgate-local $K -y"
./spendgated tx bank send alice $AGENT 10000stake $TX
```

Alice sets a policy for the agent: 1000stake per payment, 2500stake per day, only the shop, valid for one hour:

```bash
EXPIRES=$(( $(date +%s) + 3600 ))
./spendgated tx spendlimit set-policy $AGENT 1000stake 2500stake $SHOP $EXPIRES --from alice $TX
./spendgated q spendlimit policy $ALICE $AGENT --home $H
./spendgated q spendlimit remaining $ALICE $AGENT --home $H
```

The agent spends, and the owner revokes:

```bash
./spendgated tx spendlimit spend $ALICE $SHOP 1000stake --from agent $TX
./spendgated tx spendlimit revoke-policy $AGENT --from alice $TX
```

Wait a few seconds between transactions so each lands in its own block, then check the result with `./spendgated q tx <txhash> --home $H`.

## What the local demo showed

The demo ran the policy above through every rule:

| Step | Result | Left today |
|---|---|---|
| Alice sets the policy | ok | 2500stake |
| Agent pays the shop 1000stake | ok | 1500stake |
| Agent pays the shop 1500stake | rejected, code 1106: over the per-payment cap | 1500stake |
| Agent pays the shop 1000stake | ok | 500stake |
| Agent pays the shop 1000stake | rejected, code 1107: over the daily cap | 500stake |
| Agent pays bob 500stake | rejected, code 1104: not on the allowlist | 500stake |
| Alice revokes, agent pays the shop 100stake | rejected, code 1102: no policy | none |

The shop ended with 2000stake, all of it from Alice's account.

## What a web version could look like

These are concept mockups of a block explorer and an owner console for spendgate. The repo has no web front end; the chain runs from the command line. Policy amounts, error codes, reasons and addresses come from the local demo above. Block heights, hashes and times are illustrative.

Explorer: the demo's transactions, with each refused spend's code and reason.

<img src="docs/ui-explorer.png" alt="Concept mockup: block explorer listing the demo transactions, two paid spends and four refused" width="820">

A refused spend: every policy check in the order the module runs them, and the one that failed.

<img src="docs/ui-tx.png" alt="Concept mockup: transaction refused with code 1107, over the daily cap, with 500stake left today" width="820">

Owner console: today's remaining budget, the rules, the agent's recent spends, and editing or revoking the policy.

<img src="docs/ui-policy.png" alt="Concept mockup: owner console showing 500 of 2500 stake left today for the shopping agent" width="820">

Module page: the messages, queries, events and error codes of x/spendlimit.

<img src="docs/ui-module.png" alt="Concept mockup: spendlimit module page with messages, queries, events and error codes 1101 to 1110" width="820">

## Tests

```bash
go test ./...
```

The keeper tests cover each policy rule at its exact boundary: the per-payment cap, the daily cap, the denom check, the allowlist, blocked recipients, expiry at the exact second, and the rollover from 23:59:59 to 00:00:00 UTC. They also cover revoking a policy, an agent with no policy for that owner, an owner whose balance is too low (nothing is recorded), and policies surviving a genesis export and import. Policy setup is tested too: each SetPolicy rule on caps, denoms, allowlist entries (including blocked addresses), expiry and the agent address, and genesis validation of addresses, caps, denoms and duplicate owner and agent pairs.

CI runs `go build ./...` and `go test ./...` on every push to main.

## Design choices

- **Fixed UTC days, not a rolling 24 hours.** The daily cap resets when block time crosses 00:00 UTC. It needs only one stored total per policy. It also means an agent could spend the full cap at 23:59 and again at 00:00. A rolling window would stop that at the cost of more storage.
- **Block time is the clock.** Expiry and the daily reset both use block time, which validators set. On a single local validator that is simply the machine's clock.
- **One policy per owner and agent.** Setting a new policy replaces the old one and resets the day's total. An owner can give different agents different policies.
- **Nothing moves unless every rule passes.** The spend total and the bank transfer are part of the same transaction, so a failed transfer records nothing.
- **Module accounts cannot be paid.** Allowlist entries and recipients are checked against the bank module's blocked addresses.

## Limits of this prototype

- Local chains only. Not audited.
- Each policy uses one denom for both caps.
- There is no cap per recipient, only per payment and per day.
- After the UTC day changes, the policy query already shows today's total as 0, before the next spend stores the reset.
- The message simulation files are still Ignite's placeholders, so simulation tests do not exercise the module.

## Changes to the Ignite scaffold

Scaffolded with Ignite v30.0.0-rc.2. The template's unpinned tools no longer resolve, so buf and quic-go are pinned, golangci-lint is removed, and unused imports were cleaned with goimports. [PINNED.md](PINNED.md) lists each change and the error it fixes. The module's messages, queries and policy type were scaffolded with Ignite. The keeper logic and tests in `x/spendlimit` were written by hand. The chain is run with `spendgated` directly, not with `ignite chain serve`.

## Related work

Agent spending limits on other payment rails, from the same author:

- [agent-budget-conformance](https://github.com/proofofian/agent-budget-conformance): agent spending-limit tests for Lightning
- [x402-budget-conformance](https://github.com/proofofian/x402-budget-conformance): agent spending-limit tests for x402 payments on Base

## Author

Ian Staley. MIT License.
