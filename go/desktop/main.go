// Command desktop is the Worldloom desktop app: the Go server and the embedded React UI in a native
// webview (Wails v2). There is no Node and no TCP port: the webview talks to /api/v1 through Wails'
// in-process asset handler, and every request still carries the per-launch token.
package main

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/reeper316099/worldloom/internal/jsonstore"
	"github.com/reeper316099/worldloom/internal/server"
	"github.com/reeper316099/worldloom/internal/shared"
	"github.com/reeper316099/worldloom/internal/ui"
)

//go:embed all:starters
var starterFS embed.FS

// appDir holds launcher state (chosen data folder, window geometry). It is the default data folder too.
func appDir() string { return server.DefaultDataDir() }

// launcherFile is a launcher file in appDir/config. Earlier versions kept it (as old) at the top level of
// appDir; that copy is moved over the first time.
func launcherFile(name, old string) string {
	p := filepath.Join(appDir(), "config", name)
	was := filepath.Join(appDir(), old)
	if _, err := os.Stat(p); os.IsNotExist(err) {
		if _, err := os.Stat(was); err == nil && os.MkdirAll(filepath.Dir(p), 0o755) == nil && os.Rename(was, p) != nil {
			return was
		}
	}
	return p
}

func metaFile() string { return launcherFile("launcher.json", "meta.json") }

type meta struct {
	DataDir string `json:"dataDir,omitempty"`
}

func readMeta() meta {
	var m meta
	if b, err := os.ReadFile(metaFile()); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

type winState struct {
	X      *int `json:"x,omitempty"`
	Y      *int `json:"y,omitempty"`
	Width  int  `json:"width"`
	Height int  `json:"height"`
	Max    bool `json:"max,omitempty"`
}

func stateFile() string { return launcherFile("window.json", "window-state.json") }

func loadState() winState {
	s := winState{Width: 1360, Height: 880}
	if b, err := os.ReadFile(stateFile()); err == nil {
		_ = json.Unmarshal(b, &s)
	}
	if s.Width < 720 || s.Height < 520 {
		s.Width, s.Height = 1360, 880
	}
	return s
}

// Desktop is bound into the page as window.go.main.Desktop.
type Desktop struct {
	ctx     context.Context
	token   string
	dataDir string
	mu      sync.Mutex
}

// Config hands the per-launch token to the page (relative URLs: the API is same-origin).
func (d *Desktop) Config() map[string]string {
	return map[string]string{"baseUrl": "", "token": d.token, "transport": "wails"}
}

// SmokeDone is called by the page in smoke-test mode (WORLDLOOM_SMOKE_FILE set): it records what the page
// saw through the in-process API and quits. Outside smoke mode it does nothing.
func (d *Desktop) SmokeDone(report string) {
	f := os.Getenv("WORLDLOOM_SMOKE_FILE")
	if f == "" {
		return
	}
	_ = os.WriteFile(f, []byte(report), 0o644)
	if os.Getenv("WORLDLOOM_SMOKE_HOLD") == "" { // measure.sh keeps the app alive to sample memory
		wruntime.Quit(d.ctx)
	}
}

// Smoke tells the page whether it runs in smoke-test mode.
func (d *Desktop) Smoke() bool { return os.Getenv("WORLDLOOM_SMOKE_FILE") != "" }

func (d *Desktop) ChooseFolder() (string, error) {
	return wruntime.OpenDirectoryDialog(d.ctx, wruntime.OpenDialogOptions{Title: "Choose a folder", CanCreateDirectories: true})
}

// ChooseDataDir stores a new data folder and restarts the app on it.
func (d *Desktop) ChooseDataDir() (string, error) {
	dir, err := wruntime.OpenDirectoryDialog(d.ctx, wruntime.OpenDialogOptions{Title: "Choose data folder", CanCreateDirectories: true})
	if err != nil || dir == "" {
		return "", err
	}
	m := readMeta()
	m.DataDir = dir
	b, _ := json.MarshalIndent(m, "", "  ")
	_ = os.MkdirAll(filepath.Join(appDir(), "config"), 0o755)
	if err := jsonstore.AtomicWrite(metaFile(), b, nil); err != nil {
		return "", err
	}
	relaunch()
	wruntime.Quit(d.ctx)
	return dir, nil
}

func (d *Desktop) RevealDataDir() {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", d.dataDir)
	case "windows":
		cmd = exec.Command("explorer", d.dataDir)
	default:
		cmd = exec.Command("xdg-open", d.dataDir)
	}
	_ = cmd.Start()
}

func relaunch() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	if runtime.GOOS == "darwin" { // relaunch the .app bundle, not the inner binary
		if app := filepath.Dir(filepath.Dir(filepath.Dir(exe))); filepath.Ext(app) == ".app" {
			_ = exec.Command("open", "-n", app).Start()
			return
		}
	}
	_ = exec.Command(exe).Start()
}

func main() {
	dataDir := os.Getenv(shared.DataDirEnv)
	if dataDir == "" {
		dataDir = readMeta().DataDir
	}
	if dataDir == "" {
		dataDir = appDir()
	}
	release, err := jsonstore.AcquireInstanceLock(dataDir)
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = release() }()

	// starter worlds ship inside the binary; unpack them next to the data so the manager can copy them
	starterDir := filepath.Join(dataDir, ".starters")
	_ = os.RemoveAll(starterDir)
	if err := copyEmbedded(starterFS, "starters", starterDir); err != nil {
		log.Fatal(err)
	}
	m := server.NewWorldManager(dataDir, server.RepoOptions{Watch: true}, starterDir)
	if err := m.Init(true); err != nil {
		log.Fatal(err)
	}
	tok := make([]byte, 24)
	_, _ = rand.Read(tok)
	d := &Desktop{token: hex.EncodeToString(tok), dataDir: dataDir}
	static := ui.FS()
	if static == nil {
		log.Fatal("the UI was not built: run `go run ./cmd/webbuild` first")
	}
	app := server.NewApp(server.AppOptions{Token: d.token, Manager: m, Static: static})
	defer app.Close()

	st := loadState()
	act := func(name string) func(*menu.CallbackData) {
		return func(*menu.CallbackData) { wruntime.EventsEmit(d.ctx, "menu", name) }
	}
	appMenu := menu.NewMenu()
	if runtime.GOOS == "darwin" {
		appMenu.Append(menu.AppMenu())
	}
	file := appMenu.AddSubmenu("File")
	file.AddText("Worlds home", keys.Combo("h", keys.CmdOrCtrlKey, keys.ShiftKey), act("home"))
	file.AddText("Settings…", keys.CmdOrCtrl(","), act("settings"))
	file.AddText("Show data folder", nil, func(*menu.CallbackData) { d.RevealDataDir() })
	if runtime.GOOS != "darwin" {
		file.AddSeparator()
		file.AddText("Quit", keys.CmdOrCtrl("q"), func(*menu.CallbackData) { wruntime.Quit(d.ctx) })
	}
	appMenu.Append(menu.EditMenu())
	view := appMenu.AddSubmenu("View")
	view.AddText("Command palette", keys.CmdOrCtrl("k"), act("palette"))
	view.AddText("Toggle author / reader mode", keys.Combo("s", keys.CmdOrCtrlKey, keys.ShiftKey), act("toggle-spoiler"))
	view.AddSeparator()
	view.AddText("Toggle full screen", keys.Combo("f", keys.CmdOrCtrlKey, keys.ControlKey), func(*menu.CallbackData) {
		if wruntime.WindowIsFullscreen(d.ctx) {
			wruntime.WindowUnfullscreen(d.ctx)
		} else {
			wruntime.WindowFullscreen(d.ctx)
		}
	})
	if runtime.GOOS == "darwin" {
		appMenu.Append(menu.WindowMenu())
	}
	help := appMenu.AddSubmenu("Help")
	help.AddText("Keyboard shortcuts", keys.Shift("/"), act("help"))

	var unsub func()
	err = wails.Run(&options.App{
		Title:            shared.AppName,
		Width:            st.Width,
		Height:           st.Height,
		MinWidth:         720,
		MinHeight:        520,
		BackgroundColour: &options.RGBA{R: 13, G: 14, B: 20, A: 255},
		StartHidden:      true,
		Menu:             appMenu,
		AssetServer:      &assetserver.Options{Handler: http.Handler(app)},
		Bind:             []any{d},
		SingleInstanceLock: &options.SingleInstanceLock{UniqueId: "dev.worldloom.app", OnSecondInstanceLaunch: func(options.SecondInstanceData) {
			wruntime.WindowUnminimise(d.ctx)
			wruntime.WindowShow(d.ctx)
		}},
		Mac: &mac.Options{About: &mac.AboutInfo{Title: shared.AppName, Message: "A local-first wiki for fictional worlds."}},
		OnStartup: func(ctx context.Context) {
			d.ctx = ctx
			// live updates: forward manager events to the page (Wails' asset handler cannot stream SSE)
			unsub = m.Subscribe(func(e map[string]any) { wruntime.EventsEmit(ctx, "wl-event", e) })
		},
		OnDomReady: func(ctx context.Context) {
			if st.X != nil && st.Y != nil {
				wruntime.WindowSetPosition(ctx, *st.X, *st.Y)
			}
			if st.Max {
				wruntime.WindowMaximise(ctx)
			}
			if os.Getenv("WORLDLOOM_SMOKE_FILE") == "" { // smoke tests never show a window
				wruntime.WindowShow(ctx)
			}
		},
		OnBeforeClose: func(ctx context.Context) bool {
			if os.Getenv("WORLDLOOM_SMOKE_FILE") != "" {
				return false
			}
			s := winState{Max: wruntime.WindowIsMaximised(ctx)}
			if s.Max || wruntime.WindowIsFullscreen(ctx) {
				prev := loadState()
				s.X, s.Y, s.Width, s.Height = prev.X, prev.Y, prev.Width, prev.Height
			} else {
				x, y := wruntime.WindowGetPosition(ctx)
				s.X, s.Y = &x, &y
				s.Width, s.Height = wruntime.WindowGetSize(ctx)
			}
			b, _ := json.Marshal(s)
			_ = os.MkdirAll(filepath.Join(appDir(), "config"), 0o755)
			_ = os.WriteFile(stateFile(), b, 0o644)
			return false
		},
		OnShutdown: func(context.Context) {
			if unsub != nil {
				unsub()
			}
			_ = m.Close()
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
