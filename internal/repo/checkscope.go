package repo

type CheckScope int

const (
	CheckAll CheckScope = iota
	CheckRepo
	CheckGlobal
)
