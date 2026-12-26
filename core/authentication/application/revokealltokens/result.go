package revokealltokens

type Result struct {
	Revoked    int
	NotRevoked []NotRevoked
}

type NotRevoked struct {
	TokenID string
	Name    string
}
