package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Parse files directly so the check covers all GOOS and GUI build tags on every runner.
func TestOfflineSource(t *testing.T) {
	err := filepath.WalkDir(".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (strings.HasPrefix(d.Name(), ".") && name != "." || slices.Contains([]string{"node_modules", "vendor", "dist", "testdata"}, d.Name())) {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		files := token.NewFileSet()
		file, err := parser.ParseFile(files, name, nil, 0)
		if err != nil {
			return err
		}
		for pos, reason := range offlineViolations(filepath.ToSlash(filepath.Dir(name)), file) {
			t.Errorf("%s: %s", files.Position(pos), reason)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Only the in-process handler and the local relay need networking symbols.
func offlineViolations(dir string, file *ast.File) map[token.Pos]string {
	problems := map[token.Pos]string{}
	imports := map[string]string{}
	for _, spec := range file.Imports {
		pkg, _ := strconv.Unquote(spec.Path.Value)
		name := path.Base(pkg)
		if spec.Name != nil {
			name = spec.Name.Name
		}
		imports[name] = pkg
		switch {
		case name == ".":
			problems[spec.Pos()] = "use a named import so networking calls can be checked"
		case pkg == "net" && dir == "internal/ipc", pkg == "net/http" && dir == "internal/gui", pkg == "net/url":
		case pkg == "net", strings.HasPrefix(pkg, "net/"), pkg == "crypto/tls", pkg == "os/exec":
			problems[spec.Pos()] = "unexpected offline import " + pkg
		case strings.Contains(strings.Split(pkg, "/")[0], ".") && !strings.HasPrefix(pkg, "github.com/Donnywork/localvault/") && !slices.Contains(offlineImports, pkg):
			problems[spec.Pos()] = "review new dependency for network access: " + pkg
		}
	}

	// Require a direct call with a literal network. A method value must not
	// escape the check and be called later with a different address family.
	unixCalls := map[*ast.SelectorExpr]bool{}
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			sel, ok := n.Fun.(*ast.SelectorExpr)
			if !ok || dir != "internal/ipc" {
				break
			}
			arg := 0
			if sel.Sel.Name == "DialContext" {
				arg = 1
			}
			if len(n.Args) > arg {
				if lit, ok := n.Args[arg].(*ast.BasicLit); ok && lit.Kind == token.STRING {
					network, _ := strconv.Unquote(lit.Value)
					unixCalls[sel] = network == "unix"
				}
			}
		case *ast.SelectorExpr:
			id, _ := n.X.(*ast.Ident)
			pkg := ""
			if id != nil && id.Obj == nil {
				pkg = imports[id.Name]
			}
			member := n.Sel.Name
			switch {
			case pkg == "net":
				if !slices.Contains([]string{"UnixAddr", "UnixConn", "UnixListener", "Dialer"}, member) && !(member == "ListenUnix" && unixCalls[n]) {
					problems[n.Pos()] = "unexpected relay API net." + member
				}
			case pkg == "net/http":
				if !slices.Contains(handlerSymbols, member) {
					problems[n.Pos()] = "unexpected handler API http." + member
				}
			case slices.Contains([]string{"Dial", "DialContext", "DialTimeout", "DialTCP", "DialUDP"}, member) && !(member == "DialContext" && unixCalls[n]):
				problems[n.Pos()] = "only the local relay may dial unix"
			case pkg == "syscall" || pkg == "golang.org/x/sys/unix" || pkg == "golang.org/x/sys/windows":
				if slices.Contains([]string{"Socket", "Socketpair", "WSASocket", "Connect", "ConnectEx", "Listen", "Bind", "Sendto", "AF_INET", "AF_INET6"}, member) {
					problems[n.Pos()] = "raw network API " + pkg + "." + member
				}
			}
		}
		return true
	})
	return problems
}

var handlerSymbols = []string{
	"Handler", "HandlerFunc", "Request", "ResponseWriter", "ServeMux", "NewServeMux", "MaxBytesReader",
	"Error", "NotFound", "MethodGet", "MethodHead", "MethodPost", "StatusOK", "StatusBadRequest",
	"StatusForbidden", "StatusConflict", "StatusMethodNotAllowed", "StatusTooManyRequests",
	"StatusInternalServerError", "StatusUnprocessableEntity", "StatusUnsupportedMediaType",
}

// Packages imported directly by vault production code. The terminal binary
// also has a separate transitive dependency check in TestNoNetworkingPackages.
var offlineImports = []string{
	"github.com/ethereum/go-ethereum/accounts/keystore", "github.com/ethereum/go-ethereum/common",
	"github.com/ethereum/go-ethereum/common/hexutil", "github.com/ethereum/go-ethereum/core/types",
	"github.com/ethereum/go-ethereum/crypto", "github.com/ethereum/go-ethereum/rlp",
	"github.com/google/uuid", "github.com/skip2/go-qrcode", "github.com/wailsapp/wails/v3/pkg/application",
	"golang.org/x/crypto/scrypt", "golang.org/x/sys/unix", "golang.org/x/sys/windows",
	"golang.org/x/sys/windows/registry", "golang.org/x/term", "golang.org/x/text/cases", "golang.org/x/text/unicode/norm",
}

func TestOfflineSourcePolicy(t *testing.T) {
	for _, tc := range []struct {
		dir, imports, expr string
		allowed            bool
	}{
		{"internal/gui", `h "net/http"`, "h.NewServeMux()", true},
		{"internal/gui", `h "net/http"`, "h.DefaultClient", false},
		{"internal/gui", `. "net/http"`, "Get", false},
		{"internal/cli", `_ "net/http/pprof"`, "0", false},
		{"internal/ipc", `n "net"`, `n.ListenUnix("unix", nil)`, true},
		{"internal/ipc", `n "net"`, `n.Listen("tcp", addr)`, false},
		{"internal/ipc", `n "net"`, `(&n.Dialer{}).DialContext(ctx, "unix", addr)`, true},
		{"internal/ipc", `n "net"`, `(&n.Dialer{}).DialContext(ctx, network, addr)`, false},
		{"internal/ipc", `n "net"`, `(&n.Dialer{}).DialContext`, false},
		{"internal/ipc", `n "net"`, "n.ListenUnix", false},
		{"internal/ipc", `s "syscall"`, "s.Socket", false},
		{"internal/gui", `_ "github.com/coder/websocket"`, "0", false},
	} {
		file, err := parser.ParseFile(token.NewFileSet(), "case.go", "package sample\nimport "+tc.imports+"\nvar _ = "+tc.expr, 0)
		if err != nil {
			t.Fatal(err)
		}
		if got := offlineViolations(tc.dir, file); (len(got) == 0) != tc.allowed {
			t.Errorf("%s: %s: %v", tc.dir, tc.expr, got)
		}
	}
}
