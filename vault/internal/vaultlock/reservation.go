package vaultlock

import (
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

func foldedName(s string) string {
	return norm.NFD.String(cases.Fold().String(norm.NFD.String(s)))
}
