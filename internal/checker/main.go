/* Package checker */
package checker

import (
	"fmt"
	"slices"
	"stellar/internal/hir"
)

func Check(ctx *hir.Context) []string {
	diags := []string{}
	diags = slices.Concat(diags, checkInvalid(ctx))
	return diags
}

func checkInvalid(ctx *hir.Context) []string {
	diags := []string{}

	for symbolID, symbolTypeID := range ctx.SymbolTypes {
		if symbolTypeID == hir.TInvalid {
			symbol := ctx.Symbols[symbolID]
			if symbol.Kind == hir.SKModule || symbol.Kind == hir.SKBuiltinGeneric {
				continue
			}
			diags = append(diags, fmt.Sprintf(
				"symbol %s has invalid type",
				ctx.Strings.Get(symbol.Name),
			))
		}
	}

	for exprID, exprTypeID := range ctx.ExprTypes {
		if exprTypeID == hir.TInvalid {
			expr := ctx.Exprs[exprID]
			if expr.Kind == hir.EKVarRef &&
				ctx.Symbols[expr.DataA].Kind == hir.SKModule {
				continue
			}
			diags = append(diags, fmt.Sprintf(
				"expression %d has invalid type",
				exprID,
			))
		}
	}

	return diags
}
