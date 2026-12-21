/* Package hir */
package hir

import (
	"encoding/binary"
	"fmt"
	"hash/maphash"
	"io"
	"math"
	"slices"
	"strings"

	"stellar/internal/ast"
	"stellar/internal/loader"

	"github.com/sanity-io/litter"
)

var stringInterner *StringInterner

type BinaryOp int

const (
	OpAdd BinaryOp = iota // +
	OpSub                 // -
	OpMul                 // *
	OpDiv                 // /
	OpMod                 // %
	OpEq                  // ==
	OpNeq                 // !=
	OpLt                  // <
	OpLte                 // <=
	OpGt                  // >
	OpGtE                 // >=
	OpAnd                 // and
	OpOr                  // or
)

var stringToBinaryOp = map[string]BinaryOp{
	"+":   OpAdd,
	"-":   OpSub,
	"*":   OpMul,
	"/":   OpDiv,
	"%":   OpMod,
	"==":  OpEq,
	"!=":  OpNeq,
	"<":   OpLt,
	"<=":  OpLte,
	">":   OpGt,
	">=":  OpGtE,
	"and": OpAnd,
	"or":  OpOr,
}

type AssignOp int

const (
	OpAddEq AssignOp = iota
	OpSubEq
	OpMulEq
	OpDivEq
	OpModEq
)

var stringToAssignOp = map[string]AssignOp{
	"+=": OpAddEq,
	"-=": OpSubEq,
	"*=": OpMulEq,
	"/=": OpDivEq,
	"%=": OpModEq,
}

type UnaryOp int

const (
	OpNot UnaryOp = iota
	OpNeg
)

type StringID int

const InvalidStringID StringID = -1

var ResultName StringID = -2
var MaybeName StringID = -3

func (sid StringID) LitterDump(w io.Writer) {
	w.Write([]byte(": " + stringInterner.Get(sid)))
}

type StringInterner struct {
	Strings []string
	ByKey   map[string]StringID
}

func (si *StringInterner) Get(id StringID) string {
	return si.Strings[id]
}

func (si *StringInterner) intern(s string) StringID {
	if id, ok := si.ByKey[s]; ok {
		return id
	}

	sid := StringID(len(si.Strings))
	si.Strings = append(si.Strings, s)

	si.ByKey[s] = sid

	return sid
}

func newStringInterner() *StringInterner {
	si := &StringInterner{}
	si.ByKey = map[string]StringID{}
	return si
}

type TypeInterner struct {
	Types    []Type
	Extra    []int
	Fixed    map[Type]TypeID
	Variadic map[uint64][]TypeID
	seed     maphash.Seed
}

func (ti *TypeInterner) Get(id TypeID) Type {
	return ti.Types[id]
}

func (ti *TypeInterner) internFixed(t Type) TypeID {
	if id, ok := ti.Fixed[t]; ok {
		return id
	}

	tid := TypeID(len(ti.Types))

	ti.Types = append(ti.Types, t)
	ti.Fixed[t] = tid

	return tid
}

func (ti *TypeInterner) internVariadic(
	kind TypeKind, items []int,
) TypeID {
	h := ti.hashVariadic(kind, items)

	for _, candidateID := range ti.Variadic[h] {
		candidateT := ti.Types[candidateID]
		start := candidateT.DataA + 1
		end := candidateT.DataA + 1 + ti.Extra[candidateT.DataA]
		if candidateT.Kind == kind &&
			slices.Equal(ti.Extra[start:end], items) {
			return candidateID
		}
	}

	start := len(ti.Extra)
	ti.Extra = append(ti.Extra, len(items))
	ti.Extra = append(ti.Extra, items...)

	typ := Type{
		Kind:  kind,
		DataA: start,
	}
	id := TypeID(len(ti.Types))
	ti.Types = append(ti.Types, typ)
	ti.Variadic[h] = append(ti.Variadic[h], id)
	return id
}

func (ti *TypeInterner) hashVariadic(
	kind TypeKind, items []int,
) uint64 {
	var h maphash.Hash
	h.SetSeed(ti.seed)

	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], uint32(kind))
	h.Write(buf[:])

	for _, v := range items {
		binary.LittleEndian.PutUint32(buf[:], uint32(v))
		h.Write(buf[:])
	}

	return h.Sum64()
}

func newTypeInterner() *TypeInterner {
	ti := &TypeInterner{
		seed: maphash.MakeSeed(),
	}
	ti.Fixed = map[Type]TypeID{}
	ti.Variadic = map[uint64][]TypeID{}

	ti.internFixed(Type{Kind: TKInvalid})
	ti.internFixed(Type{Kind: TKNever})
	ti.internFixed(Type{Kind: TKInt})
	ti.internFixed(Type{Kind: TKFloat})
	ti.internFixed(Type{Kind: TKStr})
	ti.internFixed(Type{Kind: TKBool})
	ti.internFixed(Type{Kind: TKVoid})
	ti.internFixed(Type{Kind: TKSelf})

	return ti
}

type TypeID int

const (
	TInvalid TypeID = iota
	TNever
	TInt
	TFloat
	TStr
	TBool
	TVoid
	TSelf
)

const (
	TUnresolved TypeID = -2
	NoTypeID    TypeID = -3
)

type TypeKind uint8

const (
	TKInvalid TypeKind = iota
	TKNever
	TKInt
	TKStr
	TKFloat
	TKBool
	TKVoid
	TKResult
	TKMaybe
	TKStruct
	TKEnum
	TKInterface
	TKFunc
	TKSelf
	TKTypeParam
	TKSlice
	TKTuple
)

type Type struct {
	Kind                TypeKind
	DataA, DataB, DataC int
}

type BindingKind int

const (
	BKSwitch BindingKind = iota
	BKForIndex
	BKForValue
	BKTryError
)

type SymbolID int

const NoSymbol SymbolID = -1

type SymbolKind uint8

const (
	SKInvalid SymbolKind = iota
	SKStruct
	SKEnum
	SKVariant
	SKAlias
	SKInterface
	SKFunc
	SKFuncSig
	SKVar
	SKParam
	SKModule
	SKTypeParam
	SKConst
	SKField
	SKBuiltinType
	SKBuiltinGeneric
	SKSelfType
	SKBinding
)

type Symbol struct {
	ID           SymbolID
	Name         StringID
	Kind         SymbolKind
	IsPublic     bool
	Scope        ScopeID
	Module       ModID
	TargetModule ModID
	DataA        int
	DataB        int
	DataC        int
}

type ScopeKind int

const (
	SCKUniverse ScopeKind = iota
	SCKPrelude
	SCKPackage
	SCKType
	SCKFunc
	SCKLoop
	SCKBlock
)

type ScopeID int

const NoScope ScopeID = -1

type Scope struct {
	ID      ScopeID
	Kind    ScopeKind
	Parent  ScopeID
	Symbols map[StringID]SymbolID
}

func (s *Scope) declare(name StringID, sid SymbolID) error {
	if _, ok := s.Symbols[name]; ok {
		return fmt.Errorf("already declared")
	}
	s.Symbols[name] = sid
	return nil
}

func newScope(
	parent ScopeID, kind ScopeKind,
) *Scope {
	s := &Scope{Parent: parent, Kind: kind}
	s.Symbols = map[StringID]SymbolID{}
	return s
}

type ModID int

const NoModule ModID = -1

type Module struct {
	ID    ModID
	Name  StringID
	Scope ScopeID
}

func newModule(name StringID, scope ScopeID) *Module {
	mod := &Module{
		Name:  name,
		Scope: scope,
	}
	return mod
}

type TypeExprID int

const NoTypeExpr TypeExprID = -1

type TypeExprKind int

const (
	TEKInvalid TypeExprKind = iota
	TEKNamed
	TEKSlice
	TEKTuple
	TEKFunc
	TEKMaybe
	TEKResult
)

type TypeExpr struct {
	ID   TypeExprID
	Kind TypeExprKind
	// Named/Generic: StringID
	// slice/maybe/result: element TypeExprID
	// tuple/func: start index in extra
	DataA int
	// generic/tuple/func: count of items in extra
	DataB int
	// named type parent module
	DataC int
}

type FuncMetaID int

const InvalidFuncMetaID FuncMetaID = -1

type StructMetaID int

const InvalidStructMeta StructMetaID = -1

type InterfaceMetaID int

const InvalidInterfaceMetaID InterfaceMetaID = -1

type InterfaceMeta struct {
	ID        InterfaceMetaID
	BodyScope ScopeID
	Methods   []SymbolID
}

type EnumMetaID int

const InvalidEnumMetaID EnumMetaID = -1

type ImplMetaID int

const InvalidImplMetaID ImplMetaID = -1

type ImplMeta struct {
	ID         ImplMetaID
	BodyScope  ScopeID
	TargetType TypeExprID
	Methods    []SymbolID
	Module     ModID
}

type ExprKind int

func (ek ExprKind) LitterDump(w io.Writer) {
	w.Write([]byte(" " + ekString[ek]))
}

const (
	EKInvalid ExprKind = iota
	EKStrLit
	EKIntLit
	EKFloatLit
	EKBoolLit
	EKSliceLit
	EKTupleLit
	EKBlock
	EKVarRef
	EKUnresolved
	EKInfix
	EKUnary
	EKIf
	EKVarDecl
	EKAssign
	EKReturn
	EKYield
	EKBreak
	EKContinue
	EKCall
	EKMember
	EKSubscript
	EKSliceRange
	EKTupleAccess
	EKSpread
	EKSwitch
	EKForIn
	EKLoop
	EKFunc
	EKTry
	EKMust
	EKResult
	EKMaybe
)

var ekString = map[ExprKind]string{
	EKInvalid:     "invalid",
	EKStrLit:      "str",
	EKIntLit:      "int",
	EKFloatLit:    "float",
	EKBoolLit:     "bool",
	EKSliceLit:    "slice",
	EKTupleLit:    "tuple",
	EKBlock:       "block",
	EKVarRef:      "var ref",
	EKUnresolved:  "unresolved",
	EKInfix:       "infix",
	EKUnary:       "unary",
	EKIf:          "if",
	EKVarDecl:     "var decl",
	EKAssign:      "assign",
	EKReturn:      "return",
	EKYield:       "yield",
	EKBreak:       "break",
	EKContinue:    "continue",
	EKCall:        "call",
	EKMember:      "member",
	EKSubscript:   "subscript",
	EKSliceRange:  "slice range",
	EKTupleAccess: "tuple access",
	EKSpread:      "spread",
	EKSwitch:      "switch",
	EKForIn:       "for in",
	EKLoop:        "loop",
	EKFunc:        "func",
	EKTry:         "try",
	EKMust:        "must",
	EKResult:      "result",
	EKMaybe:       "maybe",
}

type ExprID int

const NoExpressionID ExprID = -2
const InvalidExprID ExprID = -1

type Expr struct {
	ID                  ExprID
	Kind                ExprKind
	Op                  int
	DataA, DataB, DataC int
}

type Context struct {
	Strings *StringInterner

	Types       *TypeInterner
	SymbolTypes []TypeID
	ExprTypes   []TypeID

	// ConstValues holds the folded value of each constant symbol.
	ConstValues map[SymbolID]ConstValue
	LoopBreaks  map[ScopeID]bool

	Symbols        []Symbol
	Exprs          []Expr
	TypeExprs      []TypeExpr
	Extra          []int
	InterfaceMetas []InterfaceMeta
	ImplMetas      []ImplMeta
	SymbolMembers  map[SymbolID][]int
	TypeSymbols    map[TypeID]SymbolID

	Modules []*Module
	ModMap  map[*loader.Module]ModID

	Scopes   []*Scope
	Universe ScopeID
	Prelude  ScopeID

	PreludeModules []*loader.Module
	UserModules    []*loader.Module

	Resolving map[SymbolID]bool
}

func (c *Context) enclosingTopLevelScope(
	scope ScopeID,
) ScopeID {
	for scope != NoScope {
		s := c.GetScope(scope)
		if s.Kind <= SCKPackage {
			return scope
		}
		scope = s.Parent
	}
	return NoScope
}

func (c *Context) lookupIn(
	scope ScopeID, name StringID,
) (SymbolID, bool) {
	sc := c.GetScope(scope)
	if id, ok := sc.Symbols[name]; ok {
		return id, true
	}

	if sc.Parent != NoScope {
		return c.lookupIn(sc.Parent, name)
	}

	return NoSymbol, false
}

func (c *Context) addExpr(
	expr Expr,
) ExprID {
	id := ExprID(len(c.Exprs))
	expr.ID = id
	c.Exprs = append(c.Exprs, expr)
	c.ExprTypes = append(c.ExprTypes, TInvalid)
	return id
}

func (c *Context) addImplMeta(
	im ImplMeta,
) ImplMetaID {
	id := ImplMetaID(len(c.ImplMetas))
	im.ID = id
	c.ImplMetas = append(c.ImplMetas, im)
	return id
}

func (c *Context) addInterfaceMeta(
	im InterfaceMeta,
) InterfaceMetaID {
	id := InterfaceMetaID(len(c.InterfaceMetas))
	im.ID = id
	c.InterfaceMetas = append(c.InterfaceMetas, im)
	return id
}

func (c *Context) addExtra(items []int) (int, int) {
	start := len(c.Extra)
	length := 0
	for _, it := range items {
		c.Extra = append(c.Extra, it)
		length++
	}
	return start, length
}

func (c *Context) addTypeExpr(te TypeExpr) TypeExprID {
	id := TypeExprID(len(c.TypeExprs))
	te.ID = id
	c.TypeExprs = append(c.TypeExprs, te)
	return id
}

func (c *Context) addScope(sc *Scope) ScopeID {
	scid := ScopeID(len(c.Scopes))
	sc.ID = scid
	c.Scopes = append(c.Scopes, sc)
	return scid
}

func (c *Context) addSymbol(sym Symbol) SymbolID {
	sid := SymbolID(len(c.Symbols))
	sym.ID = sid
	c.Symbols = append(c.Symbols, sym)
	c.SymbolTypes = append(c.SymbolTypes, TInvalid)
	return sid
}

func (c *Context) addModule(mod *Module) ModID {
	mid := ModID(len(c.Modules))
	mod.ID = mid
	c.Modules = append(c.Modules, mod)
	return mid
}

func (c *Context) mapModule(lmod *loader.Module, mod ModID) {
	c.ModMap[lmod] = mod
}

func (c *Context) declareIn(
	scid ScopeID, name StringID, sid SymbolID,
) {
	scope := c.GetScope(scid)
	if err := scope.declare(name, sid); err != nil {
		msg := fmt.Sprintf(
			"error declaring `%s`: %v",
			c.Strings.Get(name),
			err,
		)
		panic(msg)
	}
}

func (c *Context) GetScope(scid ScopeID) *Scope {
	return c.Scopes[scid]
}

func NewContext(
	prelude, userMods []*loader.Module,
) *Context {
	c := &Context{
		PreludeModules: prelude,
		UserModules:    userMods,
		ModMap:         map[*loader.Module]ModID{},
		Resolving:      map[SymbolID]bool{},
		SymbolMembers:  map[SymbolID][]int{},
		TypeSymbols:    map[TypeID]SymbolID{},
		LoopBreaks:     map[ScopeID]bool{},
	}

	c.Types = newTypeInterner()
	c.Strings = newStringInterner()
	c.ConstValues = map[SymbolID]ConstValue{}
	stringInterner = c.Strings

	universeScope := newScope(NoScope, SCKUniverse)
	c.Universe = c.addScope(universeScope)
	preludeScope := newScope(c.Universe, SCKPrelude)
	c.Prelude = c.addScope(preludeScope)

	builtinMod := c.addModule(&Module{
		Name:  c.Strings.intern("<builtin>"),
		Scope: c.Universe,
	})

	buitlins := []struct {
		name string
		t    TypeID
	}{
		{"int", TInt},
		{"str", TStr},
		{"float", TFloat},
		{"bool", TBool},
		{"void", TVoid},
		{"Self", TSelf},
	}
	for _, bi := range buitlins {
		n := c.Strings.intern(bi.name)
		sid := c.addSymbol(Symbol{
			Name:         n,
			Kind:         SKBuiltinType,
			IsPublic:     true,
			Scope:        c.Universe,
			Module:       builtinMod,
			TargetModule: NoModule,
		})
		c.declareIn(
			c.Universe,
			n,
			sid,
		)
		c.SymbolTypes[sid] = bi.t
	}

	rname := c.Strings.intern("Result")
	ResultName = rname
	rsid := c.addSymbol(Symbol{
		Name:         rname,
		Kind:         SKBuiltinGeneric,
		IsPublic:     true,
		Scope:        c.Universe,
		Module:       builtinMod,
		TargetModule: NoModule,
	})
	c.declareIn(c.Universe, rname, rsid)

	mname := c.Strings.intern("Maybe")
	MaybeName = mname
	msid := c.addSymbol(Symbol{
		Name:         mname,
		Kind:         SKBuiltinGeneric,
		IsPublic:     true,
		Scope:        c.Universe,
		Module:       builtinMod,
		TargetModule: NoModule,
	})
	c.declareIn(c.Universe, mname, msid)

	c.createErrorSymbol(builtinMod)

	return c
}

func (c *Context) createErrorSymbol(mod ModID) {
	ename := c.Strings.intern("Error")
	sym := Symbol{
		Name:         ename,
		Kind:         SKStruct,
		IsPublic:     true,
		Scope:        c.Universe,
		Module:       mod,
		TargetModule: NoModule,
	}

	scid := c.addScope(newScope(c.Universe, SCKType))
	sym.DataA = int(scid)

	fieldSymbol := Symbol{
		Name:         c.Strings.intern("msg"),
		Kind:         SKField,
		Scope:        scid,
		Module:       mod,
		TargetModule: NoModule,
		IsPublic:     true,
	}
	fieldSymbol.DataA = int(c.addTypeExpr(TypeExpr{
		Kind:  TEKNamed,
		DataA: int(c.Strings.intern("str")),
		DataB: int(scid),
		DataC: int(NoModule),
	}))
	fieldSymbolID := c.addSymbol(fieldSymbol)
	c.declareIn(scid, fieldSymbol.Name, fieldSymbolID)

	var data []int
	data = append(data, 1, int(fieldSymbolID))
	sym.DataB, _ = c.addExtra(data)

	errSymbolID := c.addSymbol(sym)
	c.SymbolMembers[errSymbolID] = []int{int(fieldSymbolID)}
	c.declareIn(c.Universe, ename, errSymbolID)
}

// DataA: scope id
// DataB: extra index
// extra layout: [fieldCount, fieldSymbols...]
func (c *Context) collectStructDecl(
	mid ModID, scid ScopeID, node *ast.TypeDeclStmt, def *ast.StructType,
) {
	name := c.Strings.intern(node.Name)
	sym := Symbol{
		Name:         name,
		Kind:         SKStruct,
		IsPublic:     node.IsPublic,
		Scope:        scid,
		Module:       mid,
		TargetModule: NoModule,
	}

	structScope := newScope(scid, SCKType)
	structScopeID := c.addScope(structScope)
	sym.DataA = int(structScopeID)

	fields := []int{len(def.Fields)}
	for _, f := range def.Fields {
		fname := c.Strings.intern(f.Name)
		sym := Symbol{
			Name:         fname,
			Kind:         SKField,
			Scope:        structScopeID,
			Module:       mid,
			TargetModule: NoModule,
			IsPublic:     f.IsPublic,
		}
		sym.DataA = int(c.resolveTypeExpr(structScopeID, f.Type))
		sid := c.addSymbol(sym)
		c.declareIn(structScopeID, fname, sid)
		fields = append(fields, int(sid))
	}

	sym.DataB, _ = c.addExtra(fields)

	sid := c.addSymbol(sym)
	if _, ok := c.SymbolMembers[sid]; ok {
		panic("redeclaration of struct type")
	}
	c.SymbolMembers[sid] = fields[1:]
	c.declareIn(scid, name, sid)
}

func (c *Context) collectInterfaceDecl(
	mid ModID, scid ScopeID, node *ast.TypeDeclStmt, def *ast.InterfaceType,
) {
	name := c.Strings.intern(node.Name)
	sym := Symbol{
		Name:         name,
		Kind:         SKInterface,
		IsPublic:     node.IsPublic,
		Scope:        scid,
		Module:       mid,
		TargetModule: NoModule,
	}

	iScope := newScope(scid, SCKType)
	iScopeID := c.addScope(iScope)
	selfSymbol := Symbol{
		Name:         c.Strings.intern("Self"),
		Kind:         SKSelfType,
		Scope:        iScopeID,
		Module:       NoModule,
		TargetModule: NoModule,
		DataA:        int(NoTypeExpr),
	}
	c.declareIn(iScopeID, selfSymbol.Name, c.addSymbol(selfSymbol))

	meta := InterfaceMeta{
		BodyScope: iScopeID,
	}

	for _, m := range def.Methods {
		sid := c.collectFuncSig(mid, iScopeID, nil, m)
		meta.Methods = append(meta.Methods, sid)
	}

	sym.DataA = int(c.addInterfaceMeta(meta))

	sid := c.addSymbol(sym)
	c.SymbolMembers[sid] = []int{}
	for _, methodSymbolID := range meta.Methods {
		c.SymbolMembers[sid] = append(c.SymbolMembers[sid], int(methodSymbolID))
	}
	c.declareIn(scid, name, sid)
}

func (c *Context) collectEnumDecl(
	mod ModID, scope ScopeID, node *ast.TypeDeclStmt, def *ast.EnumType,
) {
	name := c.Strings.intern(node.Name)
	sym := Symbol{
		Name:         name,
		Kind:         SKEnum,
		IsPublic:     node.IsPublic,
		Scope:        scope,
		Module:       mod,
		TargetModule: NoModule,
	}

	eScope := newScope(scope, SCKType)
	eScopeID := c.addScope(eScope)
	sym.DataA = int(eScopeID)
	enumSymbolID := c.addSymbol(sym)

	variantSymbolIDs := []int{len(def.Members)}
	for _, v := range def.Members {
		sym := Symbol{
			Name:         c.Strings.intern(v.Name),
			Kind:         SKVariant,
			Module:       mod,
			Scope:        eScopeID,
			TargetModule: NoModule,
		}

		vScope := newScope(eScopeID, SCKType)
		vScopeID := c.addScope(vScope)
		sym.DataA = int(vScopeID)

		fieldSymbols := []int{len(v.Fields)}
		for _, f := range v.Fields {
			sym := Symbol{
				Name:         c.Strings.intern(f.Name),
				Kind:         SKField,
				Module:       mod,
				Scope:        vScopeID,
				TargetModule: NoModule,
			}
			sym.DataA = int(c.resolveTypeExpr(vScopeID, f.Type))
			sid := c.addSymbol(sym)
			c.declareIn(vScopeID, sym.Name, sid)
			fieldSymbols = append(fieldSymbols, int(sid))
		}
		sym.DataB, _ = c.addExtra(fieldSymbols)

		sym.DataC = int(enumSymbolID)

		sid := c.addSymbol(sym)
		if _, ok := c.SymbolMembers[sid]; ok {
			panic("redeclaration of variant symbol")
		}
		c.SymbolMembers[sid] = fieldSymbols[1:]

		c.declareIn(eScopeID, sym.Name, sid)
		variantSymbolIDs = append(variantSymbolIDs, int(sid))
	}
	sym.DataB, _ = c.addExtra(variantSymbolIDs)

	sym.ID = enumSymbolID
	if _, ok := c.SymbolMembers[enumSymbolID]; ok {
		panic("redeclaration of enum")
	}
	c.SymbolMembers[enumSymbolID] = variantSymbolIDs[1:]

	c.Symbols[enumSymbolID] = sym
	c.declareIn(scope, name, enumSymbolID)
}

func (c *Context) collectTypeDeclStmt(
	mid ModID, scid ScopeID, node *ast.TypeDeclStmt,
) {
	switch t := node.Definition.(type) {
	case *ast.StructType:
		c.collectStructDecl(mid, scid, node, t)
	case *ast.EnumType:
		c.collectEnumDecl(mid, scid, node, t)
	case *ast.InterfaceType:
		c.collectInterfaceDecl(mid, scid, node, t)
	}
}

func (c *Context) collectTypeAliasStmt(
	mod ModID, scope ScopeID, node *ast.TypeAliasStmt,
) {
	name := c.Strings.intern(node.Name)
	sym := Symbol{
		Name:         name,
		Kind:         SKAlias,
		Scope:        scope,
		Module:       mod,
		TargetModule: NoModule,
		IsPublic:     node.IsPublic,
		DataA:        int(NoTypeExpr),
	}
	sym.DataA = int(c.resolveTypeExpr(scope, node.Value))

	sid := c.addSymbol(sym)
	c.declareIn(scope, name, sid)
}

func (c *Context) collectFuncStmt(
	mod ModID, scope ScopeID, node *ast.FunctionStmt,
) SymbolID {
	sid := c.collectFuncSig(mod, scope, node, node.Signature)
	sym := c.Symbols[sid]
	bodyScope := ScopeID(c.Extra[sym.DataA])
	sym.DataC = int(c.collectExpr(bodyScope, node.Body))
	c.Symbols[sid] = sym
	return sid
}

func (c *Context) collectParams(
	mod ModID, scope ScopeID, params []*ast.Parameter,
) []int {
	var out []int
	for _, p := range params {
		pName := c.Strings.intern(p.Name)
		sym := Symbol{
			Name:         pName,
			Kind:         SKParam,
			Scope:        scope,
			Module:       mod,
			TargetModule: NoModule,
		}
		if p.Name == "self" && p.Type == nil {
			texpr := TypeExpr{
				Kind:  TEKNamed,
				DataA: int(c.Strings.intern("Self")),
				DataB: int(scope),
				DataC: int(NoModule),
			}
			teid := c.addTypeExpr(texpr)
			sym.DataA = int(teid)
		} else {
			sym.DataA = int(c.resolveTypeExpr(scope, p.Type))
		}
		sid := c.addSymbol(sym)
		c.declareIn(scope, pName, sid)
		out = append(out, int(sid))
	}
	return out
}

func (c *Context) paramType(sid SymbolID) TypeID {
	if c.SymbolTypes[sid] == TInvalid {
		sym := c.Symbols[sid]
		c.SymbolTypes[sid] = c.internTypeExpr(c.TypeExprs[sym.DataA])
	}
	return c.SymbolTypes[sid]
}

// extra data layout
// [<scope id>, <return type id>, <tp count>, <param count>, <type params>..., <params>...]
func (c *Context) collectFuncSig(
	mod ModID, scope ScopeID, stmt *ast.FunctionStmt, sig *ast.FunctionSignature,
) SymbolID {
	name := c.Strings.intern(sig.Name)
	kind := SKFunc
	if stmt == nil {
		kind = SKFuncSig
	}
	fSym := Symbol{
		Name:         name,
		Kind:         kind,
		Scope:        scope,
		Module:       mod,
		TargetModule: NoModule,
	}
	if stmt != nil {
		fSym.IsPublic = stmt.IsPublic
	}

	fScope := newScope(scope, SCKFunc)
	fScopeID := c.addScope(fScope)

	tpCount := len(sig.TypeParams)
	pCount := len(sig.Parameters)

	var typeParamSymbolIDs []int
	if stmt != nil {
		for idx, tp := range sig.TypeParams {
			tpName := c.Strings.intern(tp.Token.Literal)
			sym := Symbol{
				Name:         tpName,
				Kind:         SKTypeParam,
				Scope:        fScopeID,
				Module:       mod,
				TargetModule: NoModule,
				DataA:        idx,
				DataB:        int(NoTypeExpr),
			}
			if tp.Bound != nil {
				sym.DataB = int(c.resolveTypeExpr(fScopeID, tp.Bound))
			}
			sid := c.addSymbol(sym)
			c.declareIn(fScopeID, tpName, sid)
			typeParamSymbolIDs = append(typeParamSymbolIDs, int(sid))
		}
	}

	var returnTypeExprID TypeExprID
	if sig.ReturnType != nil {
		returnTypeExprID = c.resolveTypeExpr(fScopeID, sig.ReturnType)
	} else {
		void := TypeExpr{
			Kind:  TEKNamed,
			DataA: int(c.Strings.intern("void")),
			DataB: int(fScopeID),
			DataC: int(NoModule),
		}
		returnTypeExprID = c.addTypeExpr(void)
	}

	paramIDs := c.collectParams(mod, fScopeID, sig.Parameters)

	var extra []int
	extra = append(
		extra,
		int(fScopeID),
		int(returnTypeExprID),
		tpCount,
		pCount,
	)
	extra = append(extra, typeParamSymbolIDs...)
	extra = append(extra, paramIDs...)

	fSym.DataA, _ = c.addExtra(extra)

	fsid := c.addSymbol(fSym)
	c.declareIn(scope, name, fsid)
	return fsid
}

func (c *Context) collectConst(
	mod ModID, scope ScopeID, node *ast.VarStmt,
) {
	name := c.Strings.intern(node.Name.Literal)
	sym := Symbol{
		Name:         name,
		Kind:         SKConst,
		Scope:        scope,
		Module:       mod,
		TargetModule: NoModule,
		IsPublic:     node.IsPublic,
		DataA:        int(NoTypeExpr),
	}

	if node.Type != nil {
		sym.DataA = int(c.resolveTypeExpr(scope, node.Type))
	}

	// Collect the initializer expression. foldConst computes the value
	// in pass 2.
	initID := InvalidExprID
	if node.Value != nil {
		initID = c.collectExpr(scope, node.Value)
	}
	sym.DataB = int(initID)

	sid := c.addSymbol(sym)

	c.declareIn(scope, name, sid)
}

func (c *Context) collectExpr(
	scope ScopeID, node ast.Node,
) ExprID {
	switch t := node.(type) {
	case *ast.IntegerLiteralExpr:
		expr := Expr{
			Kind:  EKIntLit,
			DataA: int(t.Value),
		}
		return c.addExpr(expr)
	case *ast.StringLiteralExpr:
		expr := Expr{
			Kind:  EKStrLit,
			DataA: int(c.Strings.intern(t.Value)),
		}
		return c.addExpr(expr)
	case *ast.FloatLiteralExpr:
		expr := Expr{
			Kind:  EKFloatLit,
			DataA: int(math.Float64bits(t.Value)),
		}
		return c.addExpr(expr)
	case *ast.BoolLiteralExpr:
		expr := Expr{
			Kind: EKBoolLit,
		}
		if t.Value {
			expr.DataA = 1
		}
		return c.addExpr(expr)
	case *ast.SequenceLiteral:
		expr := Expr{
			Kind: EKSliceLit,
		}
		extra := []int{len(t.Elements)}
		for _, expr := range t.Elements {
			exprID := c.collectExpr(scope, expr)
			extra = append(extra, int(exprID))
		}
		expr.DataA, _ = c.addExtra(extra)
		return c.addExpr(expr)
	case *ast.TupleLiteral:
		expr := Expr{
			Kind: EKTupleLit,
		}
		extra := []int{len(t.Elements)}
		for _, el := range t.Elements {
			exprID := c.collectExpr(scope, el)
			extra = append(extra, int(exprID))
		}
		expr.DataA, _ = c.addExtra(extra)
		return c.addExpr(expr)
	case *ast.SpreadExpr:
		expr := Expr{
			Kind: EKSpread,
		}
		expr.DataA = int(c.collectExpr(scope, t.Value))
		return c.addExpr(expr)
	case *ast.SwitchExpr:
		expr := Expr{
			Kind:  EKSwitch,
			DataA: -1,
			DataB: -1,
			DataC: -1,
		}
		if t.Subject != nil {
			expr.DataC = int(c.collectExpr(scope, t.Subject))
		}
		var extra []int
		for _, arm := range t.Arms {
			armScopeID := c.addScope(newScope(scope, SCKBlock))
			patternExprID := -1
			bindingSymbolID := -1
			bodyExprID := -1
			if arm.Case != nil {
				ident, ok := arm.Case.(*ast.IdentifierExpr)
				if !ok || ident.Value != "_" {
					patternExprID = int(c.collectExpr(scope, arm.Case))
				}
			}
			if arm.Binding != nil {
				name := c.Strings.intern(arm.Binding.Value)
				sid := c.addSymbol(Symbol{
					Name:         name,
					Kind:         SKBinding,
					Scope:        armScopeID,
					Module:       NoModule,
					TargetModule: NoModule,
					DataA:        patternExprID,
					DataB:        expr.DataC,
					DataC:        int(BKSwitch),
				})
				c.declareIn(armScopeID, name, sid)
				bindingSymbolID = int(sid)
			}
			if arm.Value != nil {
				bodyExprID = int(c.collectExpr(armScopeID, arm.Value))
			}
			extra = append(
				extra,
				int(armScopeID),
				patternExprID,
				bindingSymbolID,
				bodyExprID,
			)
		}
		expr.DataA, expr.DataB = c.addExtra(extra)
		return c.addExpr(expr)
	case *ast.ForInExpr:
		// DataA: loop scope id
		// DataB: container expression id
		// DataC: extra index
		// extra layout:
		//   [idxBindingSymbolID, valBindingSymbolID, bodyExprID]
		expr := Expr{
			Kind:  EKForIn,
			DataA: int(NoScope),
			DataB: int(InvalidExprID),
			DataC: -1,
		}
		loopScopeID := c.addScope(newScope(scope, SCKLoop))
		c.LoopBreaks[loopScopeID] = false
		expr.DataA = int(loopScopeID)

		if t.Container != nil {
			expr.DataB = int(c.collectExpr(scope, t.Container))
		}

		idxSid := NoSymbol
		valSid := NoSymbol
		if t.IndexBinding.Literal != "_" {
			name := c.Strings.intern(t.IndexBinding.Literal)
			sid := c.addSymbol(Symbol{
				Name:         name,
				Kind:         SKBinding,
				Scope:        loopScopeID,
				Module:       NoModule,
				TargetModule: NoModule,
				DataA:        -1,
				DataB:        -1,
				DataC:        int(BKForIndex),
			})
			c.declareIn(loopScopeID, name, sid)
			idxSid = sid
		}
		if t.ValueBinding.Literal != "_" {
			name := c.Strings.intern(t.ValueBinding.Literal)
			sid := c.addSymbol(Symbol{
				Name:         name,
				Kind:         SKBinding,
				Scope:        loopScopeID,
				Module:       NoModule,
				TargetModule: NoModule,
				DataA:        expr.DataB,
				DataB:        -1,
				DataC:        int(BKForValue),
			})
			c.declareIn(loopScopeID, name, sid)
			valSid = sid
		}

		bodyExprID := c.collectExpr(loopScopeID, t.Body)
		extra := []int{int(idxSid), int(valSid), int(bodyExprID)}
		expr.DataC, _ = c.addExtra(extra)
		return c.addExpr(expr)
	case *ast.ForWhileExpr:
		expr := Expr{
			Kind:  EKLoop,
			DataA: int(InvalidExprID),
			DataB: int(InvalidExprID),
		}
		loopScopeID := c.addScope(newScope(scope, SCKLoop))
		c.LoopBreaks[loopScopeID] = false
		expr.DataC = int(loopScopeID)
		if t.Condition != nil {
			expr.DataA = int(c.collectExpr(scope, t.Condition))
		}
		if t.Body != nil {
			expr.DataB = int(c.collectExpr(loopScopeID, t.Body))
		}
		return c.addExpr(expr)
	case *ast.FunctionExpr:
		// data layout
		// [scopeid, rt, tpCount, pCount, tps..., p...]
		var data []int
		expr := Expr{
			Kind: EKFunc,
		}
		fScopeID := c.addScope(newScope(scope, SCKFunc))
		data = append(data, int(fScopeID))
		if t.Signature.ReturnType != nil {
			rt := c.resolveTypeExpr(scope, t.Signature.ReturnType)
			data = append(data, int(rt))
		} else {
			void := TypeExpr{
				Kind:  TEKNamed,
				DataA: int(c.Strings.intern("void")),
				DataB: int(scope),
				DataC: int(NoModule),
			}
			rt := c.addTypeExpr(void)
			data = append(data, int(rt))
		}
		// use 0 for tpCount
		data = append(data, 0, len(t.Signature.Parameters))
		paramIDs := c.collectParams(NoModule, fScopeID, t.Signature.Parameters)
		data = append(data, paramIDs...)
		expr.DataA, _ = c.addExtra(data)
		expr.DataB = int(c.collectExpr(fScopeID, t.Body))
		return c.addExpr(expr)
	case *ast.TryExpr:
		expr := Expr{
			Kind:  EKTry,
			DataB: int(InvalidExprID),
			DataC: int(NoSymbol),
		}
		expr.DataA = int(c.collectExpr(scope, t.Value))
		if t.ElseValue != nil {
			elseScopeID := c.addScope(newScope(scope, SCKBlock))
			if t.ErrName != "" {
				sym := Symbol{
					Name:         c.Strings.intern(t.ErrName),
					Kind:         SKBinding,
					Scope:        elseScopeID,
					Module:       NoModule,
					TargetModule: NoModule,
					DataA:        -1,
					DataB:        -1,
					DataC:        int(BKTryError),
				}
				sid := c.addSymbol(sym)
				c.declareIn(elseScopeID, sym.Name, sid)
				expr.DataC = int(sid)
			}
			expr.DataB = int(c.collectExpr(elseScopeID, t.ElseValue))
		}
		return c.addExpr(expr)
	case *ast.MustExpr:
		expr := Expr{
			Kind: EKMust,
		}
		expr.DataA = int(c.collectExpr(scope, t.Value))
		return c.addExpr(expr)
	case *ast.IdentifierExpr:
		sid, ok := c.lookupIn(scope, c.Strings.intern(t.Value))
		if !ok {
			return c.addExpr(Expr{
				Kind:  EKUnresolved,
				DataA: int(c.Strings.intern(t.Value)),
				DataB: int(c.enclosingTopLevelScope(scope)),
			})
		} else {
			return c.addExpr(Expr{
				Kind:  EKVarRef,
				DataA: int(sid),
			})
		}
	case *ast.InfixExpr:
		expr := Expr{
			Kind: EKInfix,
			Op:   int(stringToBinaryOp[t.Operator]),
		}
		expr.DataA = int(c.collectExpr(scope, t.Left))
		expr.DataB = int(c.collectExpr(scope, t.Right))
		return c.addExpr(expr)
	case *ast.NotExpr:
		expr := Expr{
			Kind: EKUnary,
			Op:   int(OpNot),
		}
		expr.DataA = int(c.collectExpr(scope, t.Value))
		return c.addExpr(expr)
	case *ast.NegativeExpr:
		expr := Expr{
			Kind: EKUnary,
			Op:   int(OpNeg),
		}
		expr.DataA = int(c.collectExpr(scope, t.Value))
		return c.addExpr(expr)
	case *ast.IfExpr:
		expr := Expr{
			Kind:  EKIf,
			DataA: int(InvalidExprID),
			DataB: int(InvalidExprID),
			DataC: int(InvalidExprID),
		}
		expr.DataA = int(c.collectExpr(scope, t.Condition))
		thenScopeID := c.addScope(newScope(scope, SCKBlock))
		expr.DataB = int(c.collectExpr(thenScopeID, t.Then))
		if t.Else != nil {
			elseScopeID := c.addScope(newScope(scope, SCKBlock))
			expr.DataC = int(c.collectExpr(elseScopeID, t.Else))
		}
		return c.addExpr(expr)
	case *ast.ExpressionStatement:
		return c.collectExpr(scope, t.Expression)
	case *ast.VarStmt:
		exprID := c.collectExpr(scope, t.Value)
		sym := Symbol{
			Name:     c.Strings.intern(t.Name.Literal),
			Kind:     SKVar,
			Scope:    scope,
			IsPublic: t.IsPublic,
		}
		sym.DataA = int(c.resolveTypeExpr(scope, t.Type))
		sym.DataB = int(exprID)
		sid := c.addSymbol(sym)
		c.declareIn(scope, sym.Name, sid)
		expr := Expr{
			Kind:  EKVarDecl,
			DataA: int(sid),
			DataB: int(exprID),
		}
		return c.addExpr(expr)
	case *ast.AssignStmt:
		targetID := c.collectExpr(scope, t.Target)
		valueID := c.collectExpr(scope, t.Value)
		expr := Expr{
			Kind: EKAssign,
			Op:   int(stringToAssignOp[t.Token.Literal]),
		}
		expr.DataA = int(targetID)
		expr.DataB = int(valueID)
		return c.addExpr(expr)
	case *ast.ReturnStmt:
		expr := Expr{
			Kind: EKReturn,
		}
		expr.DataA = int(c.collectExpr(scope, t.Value))
		return c.addExpr(expr)
	case *ast.EmitStmt:
		expr := Expr{
			Kind: EKYield,
		}
		expr.DataA = int(c.collectExpr(scope, t.Value))
		return c.addExpr(expr)
	case *ast.BreakStmt:
		target := c.findBreakTarget(scope)
		expr := Expr{
			Kind:  EKBreak,
			DataA: int(target),
		}
		c.LoopBreaks[target] = true
		return c.addExpr(expr)
	case *ast.ContinueStmt:
		target := c.findBreakTarget(scope)
		expr := Expr{
			Kind:  EKContinue,
			DataA: int(target),
		}
		return c.addExpr(expr)
	case *ast.MemberExpr:
		expr := Expr{
			Kind: EKMember,
		}
		expr.DataA = int(c.collectExpr(scope, t.Container))
		expr.DataB = int(c.Strings.intern(t.Member))
		return c.addExpr(expr)
	case *ast.SubscriptExpr:
		expr := Expr{
			Kind:  EKSubscript,
			DataA: int(InvalidExprID),
			DataB: int(InvalidExprID),
			DataC: int(InvalidExprID),
		}
		expr.DataA = int(c.collectExpr(scope, t.Receiver))
		switch argT := t.Argument.(type) {
		case *ast.SliceExpr:
			expr.Kind = EKSliceRange
			if argT.Start != nil {
				expr.DataB = int(c.collectExpr(scope, argT.Start))
			}
			if argT.End != nil {
				expr.DataC = int(c.collectExpr(scope, argT.End))
			}
		default:
			expr.DataB = int(c.collectExpr(scope, t.Argument))
		}
		return c.addExpr(expr)
	case *ast.SliceExpr:
		panic("slice expression only valid in subscript")
	case *ast.TupleAccessExpr:
		expr := Expr{
			Kind: EKTupleAccess,
		}
		expr.DataA = int(c.collectExpr(scope, t.Container))
		expr.DataB = t.Index
		return c.addExpr(expr)
	case *ast.CallExpr:
		expr := Expr{
			Kind: EKCall,
		}
		expr.DataA = int(c.collectExpr(scope, t.Left))
		extra := []int{len(t.Args)}
		seenName := false
		for _, arg := range t.Args {
			nameID := InvalidStringID
			if arg.Name != "" {
				seenName = true
				nameID = c.Strings.intern(arg.Name)
			} else if seenName {
				panic("positional arg after named arg")
			}
			argExprID := c.collectExpr(scope, arg.Value)
			extra = append(extra, int(nameID), int(argExprID))
		}
		expr.DataB, _ = c.addExtra(extra)
		return c.addExpr(expr)
	case *ast.ResultExpr:
		expr := Expr{
			Kind:  EKResult,
			DataB: int(InvalidExprID),
		}
		if t.IsError {
			if t.Value == nil {
				panic("empty error result")
			}
			expr.DataA = 1
		}
		if t.Value != nil {
			expr.DataB = int(c.collectExpr(scope, t.Value))
		} else {
			expr.DataB = int(NoExpressionID)
		}
		return c.addExpr(expr)
	case *ast.MaybeExpr:
		expr := Expr{
			Kind: EKMaybe,
		}
		if t.IsNone {
			if t.Value != nil {
				panic("non-empty None Maybe")
			}
			expr.DataA = 1
		} else if !t.IsNone && t.Value == nil {
			panic("empty Some()")
		}
		if t.Value != nil {
			expr.DataB = int(c.collectExpr(scope, t.Value))
		}
		return c.addExpr(expr)
	case *ast.BlockExpr:
		expr := Expr{
			Kind: EKBlock,
		}
		exprScopeID := c.addScope(newScope(scope, SCKBlock))
		expr.DataC = int(exprScopeID)
		extra := []int{len(t.Statements)}
		for _, n := range t.Statements {
			extra = append(extra, int(c.collectExpr(exprScopeID, n)))
		}
		expr.DataA, _ = c.addExtra(extra)
		return c.addExpr(expr)
	}
	return InvalidExprID
}

func (c *Context) resolveTypeExpr(scope ScopeID, t ast.Type) TypeExprID {
	switch t := t.(type) {
	case *ast.NamedType:
		// first, try to lookup the name as a type parameter
		name := c.Strings.intern(t.Name)
		te := TypeExpr{
			Kind:  TEKNamed,
			DataA: int(name),
			DataB: int(scope),
			DataC: int(NoModule),
		}

		switch {
		case name == ResultName && len(t.Args) == 1:
			te.Kind = TEKResult
			te.DataA = int(c.resolveTypeExpr(scope, t.Args[0]))
			return c.addTypeExpr(te)
		case name == MaybeName && len(t.Args) == 1:
			te.Kind = TEKMaybe
			te.DataA = int(c.resolveTypeExpr(scope, t.Args[0]))
			return c.addTypeExpr(te)
		case (name == ResultName || name == MaybeName) && len(t.Args) != 1:
			panic("invalid result or maybe type")
		}

		if len(t.Path) > 0 {
			if len(t.Path) > 1 {
				panic(fmt.Errorf(
					"qualified type paths must have at most one element",
				))
			}
			modName := c.Strings.intern(t.Path[0])
			modSymbolID, ok := c.lookupIn(scope, modName)
			if !ok {
				panic(fmt.Errorf(
					"module with name `%s` not found",
					t.Path[0],
				))
			}
			modSymbol := c.Symbols[modSymbolID]
			te.DataC = int(modSymbol.TargetModule)
		}
		return c.addTypeExpr(te)
	case *ast.SliceType:
		te := TypeExpr{
			Kind:  TEKSlice,
			DataA: int(c.resolveTypeExpr(scope, t.ElementType)),
		}
		return c.addTypeExpr(te)
	case *ast.TupleType:
		te := TypeExpr{
			Kind: TEKTuple,
		}
		var extra []int
		for _, et := range t.ElementTypes {
			eteid := c.resolveTypeExpr(scope, et)
			extra = append(extra, int(eteid))
		}
		te.DataA, te.DataB = c.addExtra(extra)
		return c.addTypeExpr(te)
	case *ast.ResultType:
		te := TypeExpr{
			Kind: TEKResult,
		}
		te.DataA = int(c.resolveTypeExpr(scope, t.Value))
		return c.addTypeExpr(te)
	case *ast.MaybeType:
		te := TypeExpr{
			Kind: TEKMaybe,
		}
		te.DataA = int(c.resolveTypeExpr(scope, t.Value))
		return c.addTypeExpr(te)
	case *ast.FunctionType:
		// [retType, tpCount, pCount,tps..., params...]
		te := TypeExpr{
			Kind: TEKFunc,
		}
		returnTypeExprID := c.resolveTypeExpr(scope, t.ReturnType)
		tpCount := 0
		pCount := len(t.Parameters)
		var paramTypeExprIDs []int
		for _, p := range t.Parameters {
			paramTypeExprIDs = append(
				paramTypeExprIDs,
				int(c.resolveTypeExpr(scope, p.Type)),
			)
		}

		var extra []int
		extra = append(
			extra,
			int(returnTypeExprID),
			tpCount,
			pCount,
		)
		extra = append(extra, paramTypeExprIDs...)
		te.DataA, _ = c.addExtra(extra)
		return c.addTypeExpr(te)
	default:
		return NoTypeExpr
	}
}

func (c *Context) collectImplDecl(
	mod ModID, scope ScopeID, node *ast.ImplDeclStmt,
) {
	target := c.resolveTypeExpr(scope, node.Target)
	targetTypeExpr := c.TypeExprs[target]
	if targetTypeExpr.DataC != int(NoModule) && targetTypeExpr.DataC != int(mod) {
		panic(fmt.Errorf(
			"cannot implement foreign type `%s`",
			c.Strings.Get(StringID(targetTypeExpr.DataA)),
		))
	}

	implScope := newScope(scope, SCKType)
	implScopeID := c.addScope(implScope)
	meta := ImplMeta{
		TargetType: target,
		BodyScope:  implScopeID,
		Module:     mod,
	}

	selfSymbol := Symbol{
		Name:         c.Strings.intern("Self"),
		Kind:         SKSelfType,
		Scope:        implScopeID,
		Module:       NoModule,
		TargetModule: NoModule,
		DataA:        int(target),
	}
	c.declareIn(implScopeID, selfSymbol.Name, c.addSymbol(selfSymbol))

	for _, m := range node.Methods {
		sid := c.collectFuncStmt(mod, meta.BodyScope, m)
		meta.Methods = append(meta.Methods, sid)
	}

	c.addImplMeta(meta)
}

func (c *Context) collectDeclarations(
	mid ModID, scid ScopeID, lmod *loader.Module,
) {
	for _, stmt := range lmod.Program.Statements {
		switch t := stmt.(type) {
		case *ast.TypeDeclStmt:
			c.collectTypeDeclStmt(mid, scid, t)
		case *ast.TypeAliasStmt:
			c.collectTypeAliasStmt(mid, scid, t)
		case *ast.VarStmt:
			c.collectConst(mid, scid, t)
		case *ast.FunctionStmt:
			c.collectFuncStmt(mid, scid, t)
		case *ast.ImplDeclStmt:
			c.collectImplDecl(mid, scid, t)
		}
	}
}

func (c *Context) declareImports(
	mod ModID, scope ScopeID, lmod *loader.Module,
) {
	for _, stmt := range lmod.Program.Statements {
		imp, ok := stmt.(*ast.ImportStmt)
		if !ok {
			continue
		}

		key := importKey(imp)
		dep, ok := lmod.Imports[key]
		if !ok {
			continue
		}
		target, ok := c.ModMap[dep]
		if !ok {
			panic(fmt.Sprintf(
				"module `%s` not collected before `%s`",
				key,
				lmod.File,
			))
		}

		name := c.Strings.intern(imp.Path[len(imp.Path)-1].Literal)
		sid := c.addSymbol(Symbol{
			Name:         name,
			Kind:         SKModule,
			Module:       mod,
			TargetModule: target,
			Scope:        scope,
		})
		c.declareIn(scope, name, sid)
	}
}

func importKey(imp *ast.ImportStmt) string {
	parts := make([]string, len(imp.Path))
	for idx, t := range imp.Path {
		parts[idx] = t.Literal
	}
	return strings.Join(parts, "::")
}

func (c *Context) collectGroup(
	mods []*loader.Module, parent ScopeID,
) {
	for _, mod := range mods {
		modScope := newScope(parent, SCKPackage)
		scid := c.addScope(modScope)
		name := c.Strings.intern(mod.Name)
		hirMod := newModule(name, scid)
		mid := c.addModule(hirMod)
		c.mapModule(mod, mid)

		c.declareImports(mid, scid, mod)
		c.collectDeclarations(mid, scid, mod)
	}
}

func (c *Context) fillPreludeScope() {
	if len(c.PreludeModules) < 1 {
		return
	}

	root := c.PreludeModules[len(c.PreludeModules)-1]
	mid, ok := c.ModMap[root]
	if !ok {
		panic("prelude root module not collected")
	}

	src := c.GetScope(c.Modules[mid].Scope)
	dst := c.GetScope(c.Prelude)
	for name, sid := range src.Symbols {
		if c.Symbols[sid].IsPublic {
			dst.Symbols[name] = sid
		}
	}
}

func (c *Context) pass1A() {
	c.collectGroup(c.PreludeModules, c.Universe)
	c.fillPreludeScope()
	c.collectGroup(c.UserModules, c.Prelude)
}

// only use when the value at `start` is the count of the proceeding values
func (c *Context) getExtraRange(start int) []int {
	count := c.Extra[start]
	s := start + 1
	e := s + count
	return c.Extra[s:e]
}

func (c *Context) internNominalTypes() {
	for _, sym := range c.Symbols {
		switch sym.Kind {
		case SKStruct:
			typ := Type{Kind: TKStruct}
			typ.DataA = int(sym.Module)
			typ.DataB = int(sym.Name)
			tid := c.Types.internFixed(typ)
			c.SymbolTypes[sym.ID] = tid
			c.TypeSymbols[tid] = sym.ID
		case SKEnum:
			typ := Type{Kind: TKEnum}
			typ.DataA = int(sym.Module)
			typ.DataB = int(sym.Name)
			tid := c.Types.internFixed(typ)
			c.SymbolTypes[sym.ID] = tid
			c.TypeSymbols[tid] = sym.ID

			variantStart := sym.DataB + 1
			variantEnd := variantStart + c.Extra[sym.DataB]
			variantSymbolIDs := c.Extra[variantStart:variantEnd]
			for _, variantSymbolID := range variantSymbolIDs {
				c.SymbolTypes[variantSymbolID] = tid
			}
		case SKInterface:
			typ := Type{Kind: TKInterface}
			typ.DataA = int(sym.Module)
			typ.DataB = int(sym.Name)
			tid := c.Types.internFixed(typ)
			c.SymbolTypes[sym.ID] = tid
			c.TypeSymbols[tid] = sym.ID
		}
	}
	for _, sym := range c.Symbols {
		switch sym.Kind {
		case SKAlias:
			tid := c.internTypeExpr(c.TypeExprs[sym.DataA])
			c.SymbolTypes[sym.ID] = tid
		case SKSelfType:
			if sym.DataA == int(NoTypeExpr) {
				c.SymbolTypes[sym.ID] = TSelf
			} else {
				c.SymbolTypes[sym.ID] = c.internTypeExpr(c.TypeExprs[sym.DataA])
			}
		}
	}
}

func (c *Context) internTypeExpr(expr TypeExpr) TypeID {
	switch expr.Kind {
	case TEKInvalid:
		panic("invalid type expression")
	case TEKNamed:
		sid, ok := c.lookupIn(ScopeID(expr.DataB), StringID(expr.DataA))
		if !ok && expr.DataC != int(NoModule) {
			mod := c.Modules[expr.DataC]
			sid, ok = c.lookupIn(mod.Scope, StringID(expr.DataA))
		}
		if !ok {
			id := expr.ID
			litter.Dump(c.TypeExprs[id])
			litter.Dump(c.Strings.Get(StringID(expr.DataA)))
			panic("Symbol not found!")
		}

		sym := c.Symbols[sid]
		switch sym.Kind {
		case SKSelfType:
			if sym.DataA == int(NoTypeExpr) {
				return TSelf
			}
			return c.internTypeExpr(c.TypeExprs[sym.DataA])
		case SKAlias:
			if c.Resolving[sym.ID] {
				panic("recursive type alias")
			}
			c.Resolving[sym.ID] = true
			defer delete(c.Resolving, sym.ID)
			if sym.DataA != int(NoTypeExpr) {
				return c.internTypeExpr(c.TypeExprs[sym.DataA])
			}
			panic("alias has no target")
		}

		return c.SymbolTypes[sid]
	case TEKSlice:
		typ := Type{
			Kind: TKSlice,
		}
		elExpr := c.TypeExprs[expr.DataA]
		typ.DataA = int(c.internTypeExpr(elExpr))
		return c.Types.internFixed(typ)
	case TEKTuple:
		start, end := expr.DataA, expr.DataA+expr.DataB
		elements := c.Extra[start:end]
		var elementIDs []int
		for _, elExprID := range elements {
			elExpr := c.TypeExprs[elExprID]
			typID := c.internTypeExpr(elExpr)
			elementIDs = append(elementIDs, int(typID))
		}
		return c.Types.internVariadic(TKTuple, elementIDs)
	case TEKFunc:
		// Data layout
		// [retType, tpcount, paramCount, tps..., params...]
		var extra []int
		returnTypeExpr := c.TypeExprs[c.Extra[expr.DataA]]
		returnTypeID := c.internTypeExpr(returnTypeExpr)
		tpCount := c.Extra[expr.DataA+1]
		if tpCount > 0 {
			panic("type params in function type annotation")
		}
		pCount := c.Extra[expr.DataA+2]
		extra = append(extra, int(returnTypeID), tpCount, pCount)

		for _, p := range c.Extra[expr.DataA+3 : expr.DataA+3+pCount] {
			pExpr := c.TypeExprs[p]
			tid := c.internTypeExpr(pExpr)
			extra = append(extra, int(tid))
		}

		return c.Types.internVariadic(TKFunc, extra)
	case TEKMaybe:
		elementExpr := c.TypeExprs[expr.DataA]
		elemTypeID := c.internTypeExpr(elementExpr)
		return c.Types.internFixed(Type{
			Kind:  TKMaybe,
			DataA: int(elemTypeID),
		})
	case TEKResult:
		elementExpr := c.TypeExprs[expr.DataA]
		elemTypeID := c.internTypeExpr(elementExpr)
		return c.Types.internFixed(Type{
			Kind:  TKResult,
			DataA: int(elemTypeID),
		})
	}
	panic("unknown type expression")
}

// layout: [rt, tpCount, pCount, tps..., params...]
func (c *Context) internFuncSig(sym Symbol) TypeID {
	typeParamCount := c.Extra[sym.DataA+2]
	paramCount := c.Extra[sym.DataA+3]

	var typeParamTypeIDs []int
	if typeParamCount > 0 {
		start := sym.DataA + 4
		end := start + typeParamCount
		for _, tpSymID := range c.Extra[start:end] {
			tpSym := c.Symbols[tpSymID]
			typ := Type{
				Kind:  TKTypeParam,
				DataA: tpSym.DataA,
				DataB: int(NoTypeID),
			}
			if tpSym.DataB != int(NoTypeExpr) {
				boundExpr := c.TypeExprs[tpSym.DataB]
				typ.DataB = int(c.internTypeExpr(boundExpr))
			}
			tpTypeID := c.Types.internFixed(typ)
			c.SymbolTypes[tpSymID] = tpTypeID
			typeParamTypeIDs = append(typeParamTypeIDs, int(tpTypeID))
		}
	}

	returnTypeExpr := c.TypeExprs[c.Extra[sym.DataA+1]]
	returnTypeID := c.internTypeExpr(returnTypeExpr)

	var paramTypeIDs []int
	if paramCount > 0 {
		start := sym.DataA + 4 + typeParamCount
		end := start + paramCount
		for _, paramSymID := range c.Extra[start:end] {
			paramSymbol := c.Symbols[paramSymID]
			paramTypeExpr := c.TypeExprs[paramSymbol.DataA]
			tid := c.internTypeExpr(paramTypeExpr)
			c.SymbolTypes[paramSymID] = tid
			paramTypeIDs = append(paramTypeIDs, int(tid))
		}
	}

	var data []int
	data = append(
		data,
		int(returnTypeID),
		typeParamCount,
		paramCount,
	)
	data = append(data, typeParamTypeIDs...)
	data = append(data, paramTypeIDs...)

	funcTypeID := c.Types.internVariadic(TKFunc, data)
	c.SymbolTypes[sym.ID] = funcTypeID
	return funcTypeID
}

func (c *Context) internValueTypes() {
	for _, sym := range c.Symbols {
		switch sym.Kind {
		case SKField:
			typExpr := c.TypeExprs[TypeExprID(sym.DataA)]
			tid := c.internTypeExpr(typExpr)
			c.SymbolTypes[sym.ID] = tid
		case SKFuncSig, SKFunc:
			c.internFuncSig(sym)
		case SKVar:
			if sym.DataA == int(NoTypeExpr) {
				continue
			}
			typeExpr := c.TypeExprs[sym.DataA]
			tid := c.internTypeExpr(typeExpr)
			c.SymbolTypes[sym.ID] = tid
		}
	}
}

func (c *Context) attachImpls() {
	for _, impl := range c.ImplMetas {
		targetTypeExpr := c.TypeExprs[impl.TargetType]
		targetTypeID := c.internTypeExpr(targetTypeExpr)
		typeSymbolID, ok := c.TypeSymbols[targetTypeID]
		if !ok {
			panic("type symbol not found")
		}

		typeSymbol := c.Symbols[typeSymbolID]
		if typeSymbol.Module != impl.Module {
			panic("no impls on foreign types")
		}

		if _, ok := c.SymbolMembers[typeSymbolID]; !ok {
			c.SymbolMembers[typeSymbolID] = []int{}
		}
		for _, methodSymbolID := range impl.Methods {
			c.SymbolMembers[typeSymbolID] = append(
				c.SymbolMembers[typeSymbolID],
				int(methodSymbolID),
			)
		}
	}
}

func (c *Context) pass2A() {
	// Nominal types first: const annotations can name them.
	c.internNominalTypes()
	c.attachImpls()
	c.foldConstants()
	c.internValueTypes()
}

// foldConstants folds the initializers of the package-level constants.
// Symbol IDs follow the source order, so a constant that refers to another
// constant finds the folded value when the IDs go up in order. A forward
// reference fails the lookup in ConstValues.
func (c *Context) foldConstants() {
	for i := range c.Symbols {
		sid := SymbolID(i)
		sym := c.Symbols[i]
		if sym.Kind != SKConst {
			continue
		}
		if err := c.foldConst(sid); err != nil {
			panic(fmt.Sprintf(
				"error in constant `%s`: %v",
				c.Strings.Get(sym.Name),
				err,
			))
		}
	}
}

func (c *Context) findBreakTarget(scope ScopeID) ScopeID {
	for s := scope; s != NoScope; s = c.Scopes[s].Parent {
		switch c.Scopes[s].Kind {
		case SCKLoop:
			return s
		case SCKFunc:
			panic("break outside of loop")
		}
	}
	panic("break outside of loop")
}

func (c *Context) resolveExprType(expr Expr) TypeID {
	switch expr.Kind {
	case EKStrLit:
		return TStr
	case EKIntLit:
		return TInt
	case EKFloatLit:
		return TFloat
	case EKBoolLit:
		return TBool
	case EKSliceLit:
		length := c.Extra[expr.DataA]
		if length < 1 {
			return c.Types.internFixed(Type{Kind: TKSlice, DataA: int(TNever)})
		}
		elementExprIDs := c.getExtraRange(expr.DataA)

		elementTypeID := TNever
		for _, elementExprID := range elementExprIDs {
			t := c.ExprTypes[elementExprID]
			if c.Exprs[elementExprID].Kind == EKSpread {
				t = TypeID(c.Types.Types[t].DataA)
			}
			joined, ok := c.joinTypes(elementTypeID, t)
			if !ok {
				panic(fmt.Errorf(
					"type %d != type %d",
					t,
					elementTypeID,
				))
			}
			elementTypeID = joined
		}

		return c.Types.internFixed(Type{
			Kind:  TKSlice,
			DataA: int(elementTypeID),
		})
	case EKTupleLit:
		extra := []int{}
		memberExprs := c.getExtraRange(expr.DataA)
		for _, memberExprID := range memberExprs {
			extra = append(extra, int(c.ExprTypes[memberExprID]))
		}
		return c.Types.internVariadic(TKTuple, extra)
	case EKBlock:
		return c.getBlockType(expr)
	case EKBreak, EKContinue, EKReturn:
		return TNever
	case EKVarRef:
		symbolID := expr.DataA
		symbol := c.Symbols[symbolID]
		if symbol.Kind == SKParam {
			return c.paramType(SymbolID(symbolID))
		}
		if symbol.Kind == SKBinding {
			return c.bindingType(SymbolID(symbolID))
		}
		return c.SymbolTypes[symbolID]
	case EKUnresolved:
		sid, ok := c.lookupIn(ScopeID(expr.DataB), StringID(expr.DataA))
		if !ok {
			panic(fmt.Errorf(
				"`%s` not found",
				c.Strings.Get(StringID(expr.DataA)),
			))
		}
		return c.SymbolTypes[sid]
	case EKInfix:
		// during type checking we will need a table of allowed type kinds
		// for each operator. prevents `struct + struct`, etc.
		lhsType := c.ExprTypes[expr.DataA]
		rhsType := c.ExprTypes[expr.DataB]
		opTypeID := getResultTypeForBinaryOp(BinaryOp(expr.Op))
		if opTypeID == NoTypeID {
			return c.unifyTypes(lhsType, rhsType)
		} else {
			return opTypeID
		}
	case EKUnary:
		valueTypeID := c.ExprTypes[expr.DataA]
		switch expr.Op {
		case int(OpNot):
			if valueTypeID != TBool {
				panic("not operator on non bool operand")
			}
			return TBool
		case int(OpNeg):
			if valueTypeID != TInt && valueTypeID != TFloat {
				panic("neg operator on non-numeric operand")
			}
			return valueTypeID
		default:
			panic("unknown operator")
		}
	case EKIf:
		if expr.DataC == int(InvalidExprID) {
			return TVoid
		}
		thenType := c.ExprTypes[expr.DataB]
		elseType := c.ExprTypes[expr.DataC]
		return c.unifyTypes(thenType, elseType)
	case EKVarDecl:
		if c.SymbolTypes[expr.DataA] == TInvalid {
			c.SymbolTypes[expr.DataA] = c.ExprTypes[expr.DataB]
		}
		return TVoid
	case EKAssign:
		return TVoid
	case EKYield:
		return c.ExprTypes[expr.DataA]
	case EKCall:
		calleeTypeID := c.ExprTypes[expr.DataA]
		if calleeTypeID == TInvalid || calleeTypeID == TUnresolved {
			return calleeTypeID
		}
		calleeType := c.Types.Types[calleeTypeID]
		switch calleeType.Kind {
		case TKFunc:
			return c.callType(expr, calleeType)
		case TKStruct, TKEnum:
			return calleeTypeID
		default:
			panic("invalid lhs in call expr")
		}
	case EKMember:
		return c.memberType(expr)
	case EKSubscript:
		receiverTypeID := c.ExprTypes[expr.DataA]
		receiverType := c.Types.Types[receiverTypeID]
		if receiverType.Kind != TKSlice {
			panic("subscript on non-slice type")
		}
		return TypeID(receiverType.DataA)
	case EKSliceRange:
		receiverTypeID := c.ExprTypes[expr.DataA]
		receiverType := c.Types.Types[receiverTypeID]
		if receiverType.Kind != TKSlice {
			panic("slice range on non-slice type")
		}
		return c.ExprTypes[expr.DataA]
	case EKTupleAccess:
		tupleTypeID := c.ExprTypes[expr.DataA]
		tupleType := c.Types.Types[tupleTypeID]
		index := expr.DataB
		if tupleType.Kind != TKTuple {
			panic("tuple access on non-tuple")
		}
		if index < 0 {
			panic("negative tuple access")
		}
		memberCount := c.Types.Extra[tupleType.DataA]
		if index+1 > memberCount {
			panic("tuple access our of range")
		}
		extraIdx := tupleType.DataA + 1 + index
		return TypeID(c.Types.Extra[extraIdx])
	case EKSpread:
		operandTypeID := c.ExprTypes[expr.DataA]
		operandType := c.Types.Types[operandTypeID]
		if operandType.Kind != TKSlice {
			panic("spread of non-slice value")
		}
		return operandTypeID
	case EKSwitch:
		var armTypes []TypeID
		for i := 0; i < expr.DataB; i += 4 {
			// [scope, pattern, binding, body]
			if bindingSymbolID := c.Extra[expr.DataA+i+2]; bindingSymbolID != -1 {
				c.bindingType(SymbolID(bindingSymbolID))
			}
			bodyExprID := c.Extra[expr.DataA+i+3]
			armTypes = append(armTypes, c.ExprTypes[bodyExprID])
		}
		return c.unifyTypes(armTypes...)
	case EKForIn:
		// [idxBinding, valBinding, body]
		for _, bindingSymbolID := range c.Extra[expr.DataC : expr.DataC+2] {
			if bindingSymbolID != int(NoSymbol) {
				c.bindingType(SymbolID(bindingSymbolID))
			}
		}
		bodyTypeID := c.ExprTypes[c.Extra[expr.DataC+2]]
		if bodyTypeID == TVoid || bodyTypeID == TNever {
			return TVoid
		}
		return c.Types.internFixed(Type{Kind: TKSlice, DataA: int(bodyTypeID)})
	case EKLoop:
		// check for infinite loop
		if expr.DataA == int(InvalidExprID) && !c.LoopBreaks[ScopeID(expr.DataC)] {
			return TNever
		}
		bodyTypeID := c.ExprTypes[expr.DataB]
		if bodyTypeID == TVoid || bodyTypeID == TNever {
			return TVoid
		}
		return c.Types.internFixed(Type{Kind: TKSlice, DataA: int(bodyTypeID)})
	case EKFunc:
		returnTypeID := c.internTypeExpr(c.TypeExprs[c.Extra[expr.DataA+1]])
		paramCount := c.Extra[expr.DataA+3]
		data := []int{int(returnTypeID), 0, paramCount}
		start := expr.DataA + 4
		for _, paramSymbolID := range c.Extra[start : start+paramCount] {
			data = append(data, int(c.paramType(SymbolID(paramSymbolID))))
		}
		return c.Types.internVariadic(TKFunc, data)
	case EKTry:
		if expr.DataC != int(NoSymbol) {
			c.bindingType(SymbolID(expr.DataC))
		}
		operandTypeID := c.ExprTypes[expr.DataA]
		okTypeID := TypeID(c.Types.Types[operandTypeID].DataA)
		if expr.DataB != int(InvalidExprID) {
			elseBodyTypeID := c.ExprTypes[expr.DataB]
			return c.unifyTypes(okTypeID, elseBodyTypeID)
		}
		return okTypeID
	case EKMust:
		operandTypeID := c.ExprTypes[expr.DataA]
		okTypeID := TypeID(c.Types.Types[operandTypeID].DataA)
		return okTypeID
	case EKResult:
		if expr.DataA == 1 {
			return c.Types.internFixed(Type{Kind: TKResult, DataA: int(TNever)})
		}
		typ := Type{Kind: TKResult}
		if expr.DataB != int(NoExpressionID) {
			typ.DataA = int(c.ExprTypes[expr.DataB])
		} else {
			typ.DataA = int(TVoid)
		}
		return c.Types.internFixed(typ)
	case EKMaybe:
		if expr.DataA == 1 {
			return c.Types.internFixed(Type{Kind: TKMaybe, DataA: int(TNever)})
		}
		typ := Type{Kind: TKMaybe}
		if expr.DataB != int(NoExpressionID) {
			typ.DataA = int(c.ExprTypes[expr.DataB])
		} else {
			typ.DataA = int(TVoid)
		}
		return c.Types.internFixed(typ)
	default:
		return TInvalid
	}
}

// memberType gives the type of the member expression `container.name`.
func (c *Context) memberType(expr Expr) TypeID {
	name := StringID(expr.DataB)
	container := c.Exprs[expr.DataA]

	// A module has no type, so look at the container expression.
	if container.Kind == EKVarRef {
		if mod := c.Symbols[container.DataA]; mod.Kind == SKModule {
			scope := c.GetScope(c.Modules[mod.TargetModule].Scope)
			// Read the module scope only. Its parents are the prelude
			// and the universe.
			sid, ok := scope.Symbols[name]
			if !ok {
				panic(fmt.Errorf(
					"module `%s` has no symbol `%s`",
					c.Strings.Get(mod.Name),
					c.Strings.Get(name),
				))
			}
			return c.SymbolTypes[sid]
		}
	}

	owner, ok := c.memberOwner(c.ExprTypes[expr.DataA])
	if !ok {
		panic(fmt.Errorf(
			"type %d has no members, member `%s`",
			c.ExprTypes[expr.DataA],
			c.Strings.Get(name),
		))
	}
	members := c.SymbolMembers[owner]
	if variantID, ok := c.bindingVariant(container, members); ok {
		members = slices.Concat(c.SymbolMembers[variantID], members)
	}
	if sid, ok := c.findMember(members, name); ok {
		return c.SymbolTypes[sid]
	}
	panic(fmt.Errorf("member `%s` not found", c.Strings.Get(name)))
}

// memberOwner gives the symbol that holds the members of a type. A type
// parameter uses the members of its bound.
func (c *Context) memberOwner(tid TypeID) (SymbolID, bool) {
	if tid < 0 {
		return NoSymbol, false
	}
	if t := c.Types.Types[tid]; t.Kind == TKTypeParam {
		if t.DataB == int(NoTypeID) {
			return NoSymbol, false
		}
		tid = TypeID(t.DataB)
	}
	sid, ok := c.TypeSymbols[tid]
	return sid, ok
}

// bindingVariant gives the variant symbol of a switch binding with a
// variant case, for example `a` in `Action.Add as a`.
func (c *Context) bindingVariant(
	container Expr, members []int,
) (SymbolID, bool) {
	if container.Kind != EKVarRef {
		return NoSymbol, false
	}
	b := c.Symbols[container.DataA]
	if b.Kind != SKBinding || b.DataC != int(BKSwitch) || b.DataA == -1 {
		return NoSymbol, false
	}
	pattern := c.Exprs[b.DataA]
	if pattern.Kind != EKMember {
		return NoSymbol, false
	}
	sid, ok := c.findMember(members, StringID(pattern.DataB))
	if !ok || c.Symbols[sid].Kind != SKVariant {
		return NoSymbol, false
	}
	return sid, true
}

// findMember gives the member symbol with the name.
func (c *Context) findMember(members []int, name StringID) (SymbolID, bool) {
	for _, sid := range members {
		if c.Symbols[sid].Name == name {
			return SymbolID(sid), true
		}
	}
	return NoSymbol, false
}

// bindingType gives the type of a binding symbol and stores it.
func (c *Context) bindingType(sid SymbolID) TypeID {
	if c.SymbolTypes[sid] == TInvalid {
		c.SymbolTypes[sid] = c.getBindingType(sid)
	}
	return c.SymbolTypes[sid]
}

// callType gives the result type of a call to a function type. It
// replaces the type parameters in the return type with the argument types.
func (c *Context) callType(call Expr, funcType Type) TypeID {
	// [count, ret, tpCount, pCount, tps..., params...]
	start := funcType.DataA + 1
	returnTypeID := TypeID(c.Types.Extra[start])
	tpCount := c.Types.Extra[start+1]
	pCount := c.Types.Extra[start+2]
	if tpCount == 0 {
		return returnTypeID
	}
	paramStart := start + 3 + tpCount
	params := c.Types.Extra[paramStart : paramStart+pCount]

	// [argCount, name, expr, name, expr, ...]
	argCount := c.Extra[call.DataB]
	// A method type has `self` as its first parameter, but the call has
	// no argument for it. Thus match the arguments to the last parameters.
	offset := pCount - argCount
	if offset < 0 {
		panic("too many arguments in call")
	}
	bindings := map[int]TypeID{}
	for i := range argCount {
		argExprID := c.Extra[call.DataB+2+2*i]
		c.bindTypeParams(
			TypeID(params[offset+i]), c.ExprTypes[argExprID], bindings,
		)
	}
	return c.substitute(returnTypeID, bindings)
}

// bindTypeParams matches a parameter type with an argument type. It
// records the argument type of each type parameter in bindings.
func (c *Context) bindTypeParams(
	param, arg TypeID, bindings map[int]TypeID,
) {
	if param < 0 || arg < 0 {
		return
	}
	p := c.Types.Types[param]
	if p.Kind == TKTypeParam {
		if _, ok := bindings[p.DataA]; !ok {
			bindings[p.DataA] = arg
		}
		return
	}
	a := c.Types.Types[arg]
	if p.Kind != a.Kind {
		return
	}
	switch p.Kind {
	case TKSlice, TKMaybe, TKResult:
		c.bindTypeParams(TypeID(p.DataA), TypeID(a.DataA), bindings)
	case TKTuple, TKFunc:
		pItems, aItems := c.typeItems(p), c.typeItems(a)
		if len(pItems) != len(aItems) {
			return
		}
		for i := range pItems {
			c.bindTypeParams(TypeID(pItems[i]), TypeID(aItems[i]), bindings)
		}
	}
}

// substitute replaces the type parameters in a type with their bindings.
func (c *Context) substitute(tid TypeID, bindings map[int]TypeID) TypeID {
	if tid < 0 {
		return tid
	}
	t := c.Types.Types[tid]
	switch t.Kind {
	case TKTypeParam:
		if b, ok := bindings[t.DataA]; ok {
			return b
		}
		return tid
	case TKSlice, TKMaybe, TKResult:
		inner := c.substitute(TypeID(t.DataA), bindings)
		return c.Types.internFixed(Type{Kind: t.Kind, DataA: int(inner)})
	case TKTuple:
		var items []int
		for _, item := range c.typeItems(t) {
			items = append(items, int(c.substitute(TypeID(item), bindings)))
		}
		return c.Types.internVariadic(TKTuple, items)
	case TKFunc:
		// [ret, tpCount, pCount, tps..., params...]
		start := t.DataA + 1
		count := c.Types.Extra[t.DataA]
		items := slices.Clone(c.Types.Extra[start : start+count])
		items[0] = int(c.substitute(TypeID(items[0]), bindings))
		for i := 3; i < len(items); i++ {
			items[i] = int(c.substitute(TypeID(items[i]), bindings))
		}
		return c.Types.internVariadic(TKFunc, items)
	default:
		return tid
	}
}

// typeItems gives the TypeIDs in a tuple or function type. For a function
// type, the list does not include the two counts.
func (c *Context) typeItems(t Type) []int {
	start := t.DataA + 1
	items := c.Types.Extra[start : start+c.Types.Extra[t.DataA]]
	if t.Kind == TKFunc {
		return slices.Concat(items[:1], items[3:])
	}
	return items
}

func (c *Context) getBindingType(sid SymbolID) TypeID {
	symbol := c.Symbols[sid]
	switch symbol.DataC {
	case int(BKForIndex):
		return TInt
	case int(BKForValue):
		containerExprTypeID := c.ExprTypes[symbol.DataA]
		containerExprType := c.Types.Types[containerExprTypeID]
		return TypeID(containerExprType.DataA)
	case int(BKTryError):
		errorSymbol, ok := c.lookupIn(c.Universe, c.Strings.intern("Error"))
		if !ok {
			panic("erropr type not declared")
		}
		return c.SymbolTypes[errorSymbol]
	case int(BKSwitch):
		return c.ExprTypes[symbol.DataB]
	default:
		panic("unknown binding type")
	}
}

func getResultTypeForBinaryOp(op BinaryOp) TypeID {
	switch op {
	case OpAdd, OpSub, OpMul, OpDiv, OpMod:
		return NoTypeID
	case OpEq, OpNeq, OpLt, OpLte, OpGt, OpGtE, OpAnd, OpOr:
		return TBool
	default:
		return TInvalid
	}
}

func (c *Context) getBlockType(expr Expr) TypeID {
	if expr.Kind != EKBlock {
		panic("not a block kind")
	}
	stmtExprIDs := c.getExtraRange(expr.DataA)
	for _, stmtExprID := range stmtExprIDs {
		stmtExpr := c.Exprs[stmtExprID]
		if stmtExpr.Kind == EKYield {
			return c.ExprTypes[stmtExprID]
		}
		if c.ExprTypes[stmtExprID] == TNever {
			return TNever
		}
	}
	return TVoid
}

// joinTypes gives the common type of a and b. A Never part fits any type,
// for example []Never and []int give []int.
func (c *Context) joinTypes(a, b TypeID) (TypeID, bool) {
	if a == b {
		return a, true
	}
	if a == TNever {
		return b, true
	}
	if b == TNever {
		return a, true
	}
	if a < 0 || b < 0 {
		return TInvalid, false
	}
	ta, tb := c.Types.Types[a], c.Types.Types[b]
	if ta.Kind != tb.Kind {
		return TInvalid, false
	}
	switch ta.Kind {
	case TKSlice, TKMaybe, TKResult:
		inner, ok := c.joinTypes(TypeID(ta.DataA), TypeID(tb.DataA))
		if !ok {
			return TInvalid, false
		}
		return c.Types.internFixed(Type{Kind: ta.Kind, DataA: int(inner)}), true
	}
	return TInvalid, false
}

func (c *Context) unifyTypes(types ...TypeID) TypeID {
	result := TInvalid
	sawNever := false
	for _, t := range types {
		switch {
		case t == TNever:
			sawNever = true
			continue
		case result == TInvalid:
			result = t
			continue
		case result != t:
			joined, ok := c.joinTypes(result, t)
			if !ok {
				return TInvalid
			}
			result = joined
		}
	}
	if result == TInvalid {
		if sawNever {
			return TNever
		}
		return TVoid
	}
	return result
}

// intern types for expressions
func (c *Context) pass3() {
	for id, expr := range c.Exprs {
		tid := c.resolveExprType(expr)
		c.ExprTypes[id] = tid
	}
}

func (c *Context) Run() {
	c.pass1A()
	c.pass2A()
	c.pass3()
}
