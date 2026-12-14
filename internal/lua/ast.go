package lua

// Expr ist ein Ausdrucksknoten.
type Expr interface{ ExprLine() int }

// Stmt ist ein Anweisungsknoten.
type Stmt interface{ StmtLine() int }

type pos struct{ Line int }

func (p pos) ExprLine() int { return p.Line }
func (p pos) StmtLine() int { return p.Line }

// --- Ausdrücke ---

type NilExpr struct{ pos }
type TrueExpr struct{ pos }
type FalseExpr struct{ pos }
type VarargExpr struct{ pos }

type NumberExpr struct {
	pos
	Raw string
}

type StringExpr struct {
	pos
	Value string
	Raw   string
}

// HashExpr ist ein Cfx-Backtick-Hash (`name`).
type HashExpr struct {
	pos
	Name string
}

type NameExpr struct {
	pos
	Name string
	Sym  *Symbol // vom Resolver gesetzt; nil = global
}

type IndexExpr struct {
	pos
	Obj Expr
	Key Expr // bei a.b ein StringExpr
}

type CallExpr struct {
	pos
	Fn   Expr
	Args []Expr
}

type MethodCallExpr struct {
	pos
	Obj    Expr
	Method string
	Args   []Expr
}

type FuncExpr struct {
	pos
	Params   []*NameExpr
	IsVararg bool
	Body     []Stmt
	Name     string // nur zur Anzeige
}

type BinExpr struct {
	pos
	Op   string
	L, R Expr
}

type UnExpr struct {
	pos
	Op string
	X  Expr
}

type ParenExpr struct {
	pos
	X Expr
}

type TableField struct {
	Key   Expr // nil = Positionsfeld
	Value Expr
}

type TableExpr struct {
	pos
	Fields []TableField
}

// --- Anweisungen ---

type LocalStmt struct {
	pos
	Names []*NameExpr
	Exprs []Expr
}

type AssignStmt struct {
	pos
	Op      string // "=" oder zusammengesetzt ("+=" ...)
	Targets []Expr
	Exprs   []Expr
}

type CallStmt struct {
	pos
	Call Expr
}

type DoStmt struct {
	pos
	Body []Stmt
}

type WhileStmt struct {
	pos
	Cond Expr
	Body []Stmt
}

type RepeatStmt struct {
	pos
	Body []Stmt
	Cond Expr
}

type IfStmt struct {
	pos
	Conds  []Expr
	Blocks [][]Stmt
	Else   []Stmt
}

type NumForStmt struct {
	pos
	Var               *NameExpr
	Start, Stop, Step Expr
	Body              []Stmt
}

type GenForStmt struct {
	pos
	Names []*NameExpr
	Exprs []Expr
	Body  []Stmt
}

// FuncStmt: function a.b.c:m() ... end; Target ist der Zuweisungsausdruck.
type FuncStmt struct {
	pos
	Target Expr
	Func   *FuncExpr
}

type LocalFuncStmt struct {
	pos
	Name *NameExpr
	Func *FuncExpr
}

type ReturnStmt struct {
	pos
	Exprs []Expr
}

type BreakStmt struct{ pos }
type GotoStmt struct {
	pos
	Label string
}
type LabelStmt struct {
	pos
	Label string
}

// DeferStmt ist die Cfx-Erweiterung "defer ... end".
type DeferStmt struct {
	pos
	Body []Stmt
}

// Symbol ist eine lokale Variable (eindeutig je Deklaration).
type Symbol struct {
	Name string
	ID   int
}
