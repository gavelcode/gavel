package evidencedto

type LayerDependency struct {
	SourceLayer string
	TargetLayer string
	SourcePkg   string
	TargetPkg   string
	File        string
	Line        int
}
