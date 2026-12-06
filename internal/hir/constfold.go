package hir

// This file folds package-level constants at compile time (spec section 4.6).
//
// Rules enforced here:
//   - An initializer is built only from literals, constants declared above,
//     and the operators of section 9.1, with unary `-` and `!`.
//   - Calls, struct construction, enum variants, and control flow are errors.
//   - A constant must be declared above the constant that uses it.
//   - Division by zero and integer overflow are errors (section 9.2).
//   - Floor division and floor modulo, as at run time (section 9.2).
//
// A fold error panics for now, like a redeclaration in declareIn.
// Replace the panic with a diagnostic when the checker gets one.
// pass2A calls foldConstants after internNominalTypes, because a const
// annotation can name a nominal type.

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

var errBadOperands = errors.New(
	"the operands of this operator are not valid in a constant",
)

// ConstValue is a value computed at compile time. A constant holds only a
// primitive or a container of primitives (spec section 4.6).
type ConstValue struct {
	TypeID TypeID
	Int    int64
	Float  float64
	Str    string
	Bool   bool
	// Items holds the elements of a container constant.
	Items []ConstValue
}

// foldConst folds the initializer of a constant symbol and stores the
// result in ConstValues and SymbolTypes.
func (c *Context) foldConst(sid SymbolID) error {
	sym := c.Symbols[sid]

	if sym.DataB == int(InvalidExprID) {
		return fmt.Errorf("the constant must have an initializer")
	}

	val, err := c.foldExpr(ExprID(sym.DataB))
	if err != nil {
		return err
	}

	if sym.DataA != int(NoTypeExpr) {
		annotated := c.internTypeExpr(c.TypeExprs[TypeExprID(sym.DataA)])
		if annotated != val.TypeID {
			return fmt.Errorf(
				"the initializer type does not match the annotation",
			)
		}
	}

	c.SymbolTypes[sid] = val.TypeID
	c.ConstValues[sid] = val
	return nil
}

// foldExpr computes the compile-time value of an expression. Only the
// expression kinds that a constant initializer can use are allowed.
func (c *Context) foldExpr(eid ExprID) (ConstValue, error) {
	e := c.Exprs[eid]

	switch e.Kind {
	case EKIntLit:
		return ConstValue{TypeID: TInt, Int: int64(e.DataA)}, nil
	case EKFloatLit:
		bits := uint64(e.DataA)
		return ConstValue{TypeID: TFloat, Float: math.Float64frombits(bits)}, nil
	case EKStrLit:
		return ConstValue{TypeID: TStr, Str: c.Strings.Get(StringID(e.DataA))}, nil
	case EKBoolLit:
		return ConstValue{TypeID: TBool, Bool: e.DataA == 1}, nil
	case EKVarRef:
		ref := c.Symbols[SymbolID(e.DataA)]
		if ref.Kind != SKConst {
			return ConstValue{}, fmt.Errorf(
				"a constant initializer can use only literals, constants " +
					"declared above, and the operators of section 9.1",
			)
		}
		if ref.DataB == int(InvalidExprID) {
			return ConstValue{}, fmt.Errorf("the constant must have an initializer")
		}
		val, ok := c.ConstValues[SymbolID(e.DataA)]
		if !ok {
			return ConstValue{}, fmt.Errorf(
				"the constant must be declared above the constant that uses it",
			)
		}
		return val, nil
	case EKUnary:
		return c.foldUnary(UnaryOp(e.Op), ExprID(e.DataA))
	case EKInfix:
		return c.foldInfix(BinaryOp(e.Op), ExprID(e.DataA), ExprID(e.DataB))
	case EKSliceLit:
		return c.foldContainer(e, TKSlice)
	case EKTupleLit:
		return c.foldContainer(e, TKTuple)
	case EKUnresolved:
		return ConstValue{}, fmt.Errorf(
			"the name `%s` does not resolve; a constant must be declared "+
				"above the constant that uses it",
			c.Strings.Get(StringID(e.DataA)),
		)
	}

	return ConstValue{}, fmt.Errorf(
		"calls, struct construction, enum variants, and control flow " +
			"are not allowed in a constant",
	)
}

// foldUnary applies a unary operator at compile time (spec section 9.1).
func (c *Context) foldUnary(op UnaryOp, eid ExprID) (ConstValue, error) {
	v, err := c.foldExpr(eid)
	if err != nil {
		return ConstValue{}, err
	}

	switch op {
	case OpNeg:
		switch v.TypeID {
		case TInt:
			if v.Int == math.MinInt64 {
				return ConstValue{}, fmt.Errorf("integer overflow")
			}
			return ConstValue{TypeID: TInt, Int: -v.Int}, nil
		case TFloat:
			return ConstValue{TypeID: TFloat, Float: -v.Float}, nil
		}
	case OpNot:
		if v.TypeID == TBool {
			return ConstValue{TypeID: TBool, Bool: !v.Bool}, nil
		}
	}

	return ConstValue{}, fmt.Errorf(
		"the operand of this unary operator has the wrong type",
	)
}

// foldInfix applies a binary operator at compile time. The rules are in
// spec sections 9.1 and 9.2.
func (c *Context) foldInfix(op BinaryOp, l, r ExprID) (ConstValue, error) {
	left, err := c.foldExpr(l)
	if err != nil {
		return ConstValue{}, err
	}
	right, err := c.foldExpr(r)
	if err != nil {
		return ConstValue{}, err
	}

	switch op {
	case OpAdd, OpSub, OpMul:
		if left.TypeID != right.TypeID {
			break
		}
		switch left.TypeID {
		case TInt:
			return c.intArith(op, left, right)
		case TFloat:
			return ConstValue{
				TypeID: TFloat,
				Float:  floatArith(op, left.Float, right.Float),
			}, nil
		case TStr:
			if op == OpAdd {
				return ConstValue{
					TypeID: TStr,
					Str:    left.Str + right.Str,
				}, nil
			}
		}
	case OpDiv:
		if left.TypeID == TInt && right.TypeID == TInt {
			if right.Int == 0 {
				return ConstValue{}, fmt.Errorf("division by zero")
			}
			q, err := checkedFloorDiv(left.Int, right.Int)
			if err != nil {
				return ConstValue{}, err
			}
			return ConstValue{TypeID: TInt, Int: q}, nil
		}
		if left.TypeID == TFloat && right.TypeID == TFloat {
			// IEEE rules: x / 0.0 gives an infinity at run time.
			return ConstValue{
				TypeID: TFloat,
				Float:  left.Float / right.Float,
			}, nil
		}
	case OpMod:
		if left.TypeID == TInt && right.TypeID == TInt {
			if right.Int == 0 {
				return ConstValue{}, fmt.Errorf("division by zero")
			}
			m, err := checkedFloorMod(left.Int, right.Int)
			if err != nil {
				return ConstValue{}, err
			}
			return ConstValue{TypeID: TInt, Int: m}, nil
		}
	case OpEq, OpNeq:
		// Comparison of containers has no rule yet (spec section 9.1).
		if left.TypeID != right.TypeID || left.TypeID == TInvalid {
			break
		}
		return ConstValue{TypeID: TBool, Bool: constEqual(left, right)}, nil
	case OpLt, OpLte, OpGt, OpGtE:
		return c.compareValues(op, left, right)
	case OpAnd, OpOr:
		if left.TypeID == TBool && right.TypeID == TBool {
			if op == OpAnd {
				return ConstValue{TypeID: TBool, Bool: left.Bool && right.Bool}, nil
			}
			return ConstValue{TypeID: TBool, Bool: left.Bool || right.Bool}, nil
		}
	}

	return ConstValue{}, fmt.Errorf(
		"the operands of this operator are not valid in a constant",
	)
}

func (c *Context) intArith(
	op BinaryOp, left, right ConstValue,
) (ConstValue, error) {
	switch op {
	case OpAdd:
		sum, err := addChecked(left.Int, right.Int)
		if err != nil {
			return ConstValue{}, err
		}
		return ConstValue{TypeID: TInt, Int: sum}, nil
	case OpSub:
		diff, err := subChecked(left.Int, right.Int)
		if err != nil {
			return ConstValue{}, err
		}
		return ConstValue{TypeID: TInt, Int: diff}, nil
	case OpMul:
		prod, err := mulChecked(left.Int, right.Int)
		if err != nil {
			return ConstValue{}, err
		}
		return ConstValue{TypeID: TInt, Int: prod}, nil
	}
	return ConstValue{}, fmt.Errorf("internal error: int arithmetic")
}

// compareValues applies the ordering operators. The operands must be int,
// float, or str pairs (spec section 9.1).
func (c *Context) compareValues(
	op BinaryOp, left, right ConstValue,
) (ConstValue, error) {
	if left.TypeID != right.TypeID {
		return ConstValue{}, errBadOperands
	}

	var cmp int
	switch left.TypeID {
	case TInt:
		cmp = cmpInt(left.Int, right.Int)
	case TFloat:
		cmp = cmpFloat(left.Float, right.Float)
	case TStr:
		cmp = strings.Compare(left.Str, right.Str)
	default:
		return ConstValue{}, errBadOperands
	}

	return ConstValue{TypeID: TBool, Bool: orderHolds(op, cmp)}, nil
}

// foldContainer folds a slice or tuple literal of primitives.
func (c *Context) foldContainer(e Expr, kind TypeKind) (ConstValue, error) {
	start, length := e.DataA, e.DataB

	var elem TypeID = TInvalid
	var items []ConstValue
	var elemIDs []int
	for i := start; i < start+length; i++ {
		v, err := c.foldExpr(ExprID(c.Extra[i]))
		if err != nil {
			return ConstValue{}, err
		}
		if i == start {
			elem = v.TypeID
		} else if v.TypeID != elem {
			return ConstValue{}, fmt.Errorf(
				"all elements of a container constant must have one type",
			)
		}
		items = append(items, v)
		elemIDs = append(elemIDs, int(elem))
	}

	if elem == TInvalid {
		return ConstValue{}, fmt.Errorf(
			"an empty container constant must have a type annotation",
		)
	}

	var tid TypeID
	if kind == TKSlice {
		tid = c.Types.internFixed(Type{Kind: TKSlice, DataA: int(elem)})
	} else {
		tid = c.Types.internVariadic(kind, elemIDs)
	}

	return ConstValue{TypeID: tid, Items: items}, nil
}

// constEqual compares two primitive constant values. Container equality
// has no rule yet, so this function never sees container values.
func constEqual(a, b ConstValue) bool {
	switch a.TypeID {
	case TInt:
		return a.Int == b.Int
	case TFloat:
		return a.Float == b.Float
	case TStr:
		return a.Str == b.Str
	case TBool:
		return a.Bool == b.Bool
	}
	return false
}

func orderHolds(op BinaryOp, cmp int) bool {
	switch op {
	case OpLt:
		return cmp < 0
	case OpLte:
		return cmp <= 0
	case OpGt:
		return cmp > 0
	case OpGtE:
		return cmp >= 0
	}
	return false
}

func cmpInt(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func cmpFloat(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func floatArith(op BinaryOp, a, b float64) float64 {
	switch op {
	case OpAdd:
		return a + b
	case OpSub:
		return a - b
	case OpMul:
		return a * b
	}
	return 0
}

// checkedFloorDiv divides with the floor rule of section 9.2.
func checkedFloorDiv(a, b int64) (int64, error) {
	if a == math.MinInt64 && b == -1 {
		return 0, fmt.Errorf("integer overflow")
	}
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q, nil
}

// checkedFloorMod takes the sign of the divisor (section 9.2).
func checkedFloorMod(a, b int64) (int64, error) {
	q, err := checkedFloorDiv(a, b)
	if err != nil {
		return 0, err
	}
	return a - q*b, nil
}

func addChecked(a, b int64) (int64, error) {
	sum := a + b
	if (a^b)&(a^sum) < 0 {
		return 0, fmt.Errorf("integer overflow")
	}
	return sum, nil
}

func subChecked(a, b int64) (int64, error) {
	diff := a - b
	if (a^b)&(a^diff) < 0 {
		return 0, fmt.Errorf("integer overflow")
	}
	return diff, nil
}

func mulChecked(a, b int64) (int64, error) {
	prod := a * b
	if b != 0 && prod/b != a {
		return 0, fmt.Errorf("integer overflow")
	}
	return prod, nil
}
