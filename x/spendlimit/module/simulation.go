package spendlimit

import (
	"math/rand"

	"github.com/cosmos/cosmos-sdk/types/module"
	simtypes "github.com/cosmos/cosmos-sdk/types/simulation"
	"github.com/cosmos/cosmos-sdk/x/simulation"

	spendlimitsimulation "spendgate/x/spendlimit/simulation"
	"spendgate/x/spendlimit/types"
)

// GenerateGenesisState creates a randomized GenState of the module.
func (AppModule) GenerateGenesisState(simState *module.SimulationState) {
	accs := make([]string, len(simState.Accounts))
	for i, acc := range simState.Accounts {
		accs[i] = acc.Address.String()
	}
	spendlimitGenesis := types.GenesisState{
		Params: types.DefaultParams(),
	}
	simState.GenState[types.ModuleName] = simState.Cdc.MustMarshalJSON(&spendlimitGenesis)
}

// RegisterStoreDecoder registers a decoder.
func (am AppModule) RegisterStoreDecoder(_ simtypes.StoreDecoderRegistry) {}

// WeightedOperations returns the all the gov module operations with their respective weights.
func (am AppModule) WeightedOperations(simState module.SimulationState) []simtypes.WeightedOperation {
	operations := make([]simtypes.WeightedOperation, 0)
	const (
		opWeightMsgSetPolicy          = "op_weight_msg_spendlimit"
		defaultWeightMsgSetPolicy int = 100
	)

	var weightMsgSetPolicy int
	simState.AppParams.GetOrGenerate(opWeightMsgSetPolicy, &weightMsgSetPolicy, nil,
		func(_ *rand.Rand) {
			weightMsgSetPolicy = defaultWeightMsgSetPolicy
		},
	)
	operations = append(operations, simulation.NewWeightedOperation(
		weightMsgSetPolicy,
		spendlimitsimulation.SimulateMsgSetPolicy(am.authKeeper, am.bankKeeper, am.keeper, simState.TxConfig),
	))
	const (
		opWeightMsgRevokePolicy          = "op_weight_msg_spendlimit"
		defaultWeightMsgRevokePolicy int = 100
	)

	var weightMsgRevokePolicy int
	simState.AppParams.GetOrGenerate(opWeightMsgRevokePolicy, &weightMsgRevokePolicy, nil,
		func(_ *rand.Rand) {
			weightMsgRevokePolicy = defaultWeightMsgRevokePolicy
		},
	)
	operations = append(operations, simulation.NewWeightedOperation(
		weightMsgRevokePolicy,
		spendlimitsimulation.SimulateMsgRevokePolicy(am.authKeeper, am.bankKeeper, am.keeper, simState.TxConfig),
	))
	const (
		opWeightMsgSpend          = "op_weight_msg_spendlimit"
		defaultWeightMsgSpend int = 100
	)

	var weightMsgSpend int
	simState.AppParams.GetOrGenerate(opWeightMsgSpend, &weightMsgSpend, nil,
		func(_ *rand.Rand) {
			weightMsgSpend = defaultWeightMsgSpend
		},
	)
	operations = append(operations, simulation.NewWeightedOperation(
		weightMsgSpend,
		spendlimitsimulation.SimulateMsgSpend(am.authKeeper, am.bankKeeper, am.keeper, simState.TxConfig),
	))

	return operations
}

// ProposalMsgs returns msgs used for governance proposals for simulations.
func (am AppModule) ProposalMsgs(simState module.SimulationState) []simtypes.WeightedProposalMsg {
	return []simtypes.WeightedProposalMsg{}
}
