package spendlimit

import (
	autocliv1 "cosmossdk.io/api/cosmos/autocli/v1"

	"spendgate/x/spendlimit/types"
)

// AutoCLIOptions implements the autocli.HasAutoCLIConfig interface.
func (am AppModule) AutoCLIOptions() *autocliv1.ModuleOptions {
	return &autocliv1.ModuleOptions{
		Query: &autocliv1.ServiceCommandDescriptor{
			Service: types.Query_serviceDesc.ServiceName,
			RpcCommandOptions: []*autocliv1.RpcCommandOptions{
				{
					RpcMethod: "Params",
					Use:       "params",
					Short:     "Shows the parameters of the module",
				},
				{
					RpcMethod:      "Policy",
					Use:            "policy [owner] [agent]",
					Short:          "Query policy",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{{ProtoField: "owner"}, {ProtoField: "agent"}},
				},
				{
					RpcMethod:      "Remaining",
					Use:            "remaining [owner] [agent]",
					Short:          "Query remaining",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{{ProtoField: "owner"}, {ProtoField: "agent"}},
				},
			},
		},
		Tx: &autocliv1.ServiceCommandDescriptor{
			Service:              types.Msg_serviceDesc.ServiceName,
			EnhanceCustomCommand: true, // only required if you want to use the custom command
			RpcCommandOptions: []*autocliv1.RpcCommandOptions{
				{
					RpcMethod: "UpdateParams",
					Skip:      true, // skipped because authority gated
				},
				{
					RpcMethod:      "SetPolicy",
					Use:            "set-policy [agent] [per-tx-cap] [daily-cap] [allowlist] [expires-at]",
					Short:          "Send a set-policy tx",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{{ProtoField: "agent"}, {ProtoField: "per_tx_cap"}, {ProtoField: "daily_cap"}, {ProtoField: "allowlist"}, {ProtoField: "expires_at"}},
				},
				{
					RpcMethod:      "RevokePolicy",
					Use:            "revoke-policy [agent]",
					Short:          "Send a revoke-policy tx",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{{ProtoField: "agent"}},
				},
				{
					RpcMethod:      "Spend",
					Use:            "spend [owner] [to] [amount]",
					Short:          "Send a spend tx",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{{ProtoField: "owner"}, {ProtoField: "to"}, {ProtoField: "amount"}},
				},
			},
		},
	}
}
