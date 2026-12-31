package judgeworkspace

type (
	Options     = runOptions
	Deps        = runDeps
	Preparation = preparation
	GateSources = gateSources
	TargetFiles = targetFiles
	LeftOut     = leftOut
	LookingFor  = lookingFor
)

var (
	RunProject               = runProject
	RunLocal                 = runLocal
	RunServer                = runServer
	MarkWhereTheGateCameFrom = markWhereTheGateCameFrom
	BranchToCompareWith      = branchToCompareWith
	CheckoutHasNoBranch      = checkoutHasNoBranch
	PullRequestNotFiled      = pullRequestNotFiled
	StoresVerdict            = storesVerdict
	ErrProjectOutOfScope     = errProjectOutOfScope
	MapSubmitResult          = mapSubmitResult
	BridgeSpecs              = bridgeSpecs
)

func OptionsOf(command Command) Options { return command.options() }
