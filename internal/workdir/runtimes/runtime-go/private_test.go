package runtimego

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"

	"github.com/kazhuravlev/optional"
	"github.com/kazhuravlev/toolset/internal/fsh"

	"github.com/kazhuravlev/toolset/internal/prog"
	"github.com/stretchr/testify/require"
)

func Test_parse(t *testing.T) {
	rt := newTestRuntime(t)

	f := func(name, in string, exp moduleInfo) {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			mod, err := rt.parse(ctx, in)
			require.NoError(t, err)
			require.NotEmpty(t, mod)
			require.Equal(t, exp, *mod)
		})
	}

	f("wo_version", "golang.org/x/tools/cmd/goimports", moduleInfo{
		Mod:       prog.NewLatest("golang.org/x/tools/cmd/goimports"),
		Program:   "goimports",
		IsPrivate: false,
	})
	f("github_latest", "github.com/kisielk/errcheck@latest", moduleInfo{
		Mod:       prog.NewLatest("github.com/kisielk/errcheck"),
		Program:   "errcheck",
		IsPrivate: false,
	})
	f("with_ver", "github.com/bufbuild/buf/cmd/buf@v1.47.2", moduleInfo{
		Mod:       prog.NewVer("github.com/bufbuild/buf/cmd/buf", "v1.47.2"),
		Program:   "buf",
		IsPrivate: false,
	})
	f("v2_version", "github.com/goreleaser/goreleaser/v2", moduleInfo{
		Mod:       prog.NewLatest("github.com/goreleaser/goreleaser/v2"),
		Program:   "goreleaser",
		IsPrivate: false,
	})
}

func Test_fetchModule(t *testing.T) {
	rt := newTestRuntime(t)

	f := func(name, link string, exp moduleInfo) {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			mod, err := rt.fetchModule(ctx, link)
			require.NoError(t, err)
			require.NotEmpty(t, mod)
			require.Equal(t, exp, *mod)
		})
	}

	f("with_ver", "github.com/bufbuild/buf/cmd/buf@v1.47.2", moduleInfo{
		Mod:             prog.NewVer("github.com/bufbuild/buf/cmd/buf", "v1.47.2"),
		Program:         "buf",
		IsPrivate:       false,
		ResolvedModPath: "github.com/bufbuild/buf",
	})
	f("v2_version", "github.com/goreleaser/goreleaser/v2@v2.5.1", moduleInfo{
		Mod:             prog.NewVer("github.com/goreleaser/goreleaser/v2", "v2.5.1"),
		Program:         "goreleaser",
		IsPrivate:       false,
		ResolvedModPath: "github.com/goreleaser/goreleaser/v2",
	})
}

func Test_getGoVersion(t *testing.T) {
	goBin, err := exec.LookPath("go")
	require.NoError(t, err, "install go")

	ctx := context.Background()
	goVersion, err := getGoVersion(ctx, goBin)
	require.NoError(t, err)
	require.NotEmpty(t, goVersion)
	require.True(t, strings.HasPrefix(goVersion, "1.")) // NOTE(zhuravlev): should looks like 1.23.4
}

func newTestRuntime(t *testing.T) *Runtime {
	t.Helper()

	fs := fsh.NewRealFS()
	goBin, err := exec.LookPath("go")
	require.NoError(t, err, "install go")

	ctx := context.Background()
	goVersion, err := getGoVersion(ctx, goBin)
	require.NoError(t, err)

	binDir := t.TempDir()

	rt, err := New(fs, binDir, goBin, goVersion, optional.Empty[string]())
	require.NoError(t, err)

	return rt
}

// Test_fetchModule_uppercasePath checks that upper-case letters in a module path are
// escaped ("Khan" => "!khan") as required by the Go module proxy protocol.
func Test_fetchModule_uppercasePath(t *testing.T) {
	var gotPaths []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPaths = append(gotPaths, r.URL.EscapedPath())

		if r.URL.EscapedPath() != "/github.com/!khan/genqlient/@v/v0.8.1.info" {
			w.WriteHeader(http.StatusNotFound)
			return
		}

		_ = json.NewEncoder(w).Encode(fetchedMod{Version: "v0.8.1"})
	}))
	defer srv.Close()

	rt := newTestRuntimeWithTransport(t, srv)

	mod, err := rt.fetchModule(context.Background(), "github.com/Khan/genqlient@v0.8.1")
	require.NoError(t, err, "requested paths: %v", gotPaths)
	require.Equal(t, "github.com/Khan/genqlient", mod.ResolvedModPath)
	require.Equal(t, "v0.8.1", mod.Mod.Version())
}
