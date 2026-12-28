package judgeworkspace

type (
	Options     = runOptions
	Deps        = runDeps
	Preparation = preparation
	GateSources = gateSources
	TargetFiles = targetFiles
)

var (
	RunProject               = runProject
	RunLocal                 = runLocal
	RunServer                = runServer
	MarkWhereTheGateCameFrom = markWhereTheGateCameFrom
	BranchToCompareWith      = branchToCompareWith
	PullRequestHasNoBranch   = pullRequestHasNoBranch
	StoresVerdict            = storesVerdict
	ErrProjectOutOfScope     = errProjectOutOfScope
	MapSubmitResult          = mapSubmitResult
	BridgeSpecs              = bridgeSpecs
	NewViolationsOf          = newViolationsOf
)

func OptionsOf(command Command) Options { return command.options() }
