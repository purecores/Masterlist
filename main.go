package main

import (
	"bytes"
	"embed"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"
)

//go:embed data/masterlist.db
var seedDatabase []byte

//go:embed assets/mygo-sqlite3.dll
var embeddedSQLiteDLL []byte

//go:embed assets/fonts/*.ttf
var embeddedFonts embed.FS

//go:embed assets/eplan_headings.json
var embeddedEplanHeadings []byte

//go:embed icons/*.svg
var iconFiles embed.FS

//go:embed resources/icon.png
var appIconBytes []byte

var (
	iconMu        sync.RWMutex
	icons         = map[string]*ui.SVG{}
	appIconBitmap *ui.Bitmap
	trayIconBytes []byte
)

func init() {
	if len(appIconBytes) == 0 {
		return
	}
	appIconBitmap, _ = ui.DecodeBitmap(appIconBytes)
	if img, err := png.Decode(bytes.NewReader(appIconBytes)); err == nil {
		// Slightly trim outer safe margin for the tiny Windows notification tray so the
		// icon reads at full QQ-like visual weight at 16px/24px/32px across 100%-200% DPI.
		b := img.Bounds()
		trim := min(b.Dx(), b.Dy()) * 4 / 100
		srcRect := image.Rect(b.Min.X+trim, b.Min.Y+trim, b.Max.X-trim, b.Max.Y-trim)
		dst := image.NewNRGBA(image.Rect(0, 0, 48, 48))
		draw.CatmullRom.Scale(dst, dst.Bounds(), img, srcRect, draw.Over, nil)
		var buf bytes.Buffer
		if png.Encode(&buf, dst) == nil {
			trayIconBytes = buf.Bytes()
		}
	}
}

func icon(name string) *ui.SVG {
	iconMu.RLock()
	svg, ok := icons[name]
	iconMu.RUnlock()
	if ok {
		return svg
	}
	data, err := iconFiles.ReadFile("icons/" + name + ".svg")
	if err != nil {
		return nil
	}
	svg = ui.MustParseSVG(data)
	iconMu.Lock()
	icons[name] = svg
	iconMu.Unlock()
	return svg
}

func registerAppFonts(exeDir string) {
	if entries, err := embeddedFonts.ReadDir("assets/fonts"); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			low := strings.ToLower(e.Name())
			family := ""
			switch {
			case strings.Contains(low, "inter"):
				family = "Inter"
			case strings.Contains(low, "maplemono"):
				family = "Maple Mono"
			default:
				continue
			}
			if data, err := embeddedFonts.ReadFile("assets/fonts/" + e.Name()); err == nil && len(data) > 0 {
				_ = ui.RegisterFont(data, family)
			}
		}
	}
	// Optionally load custom fonts placed in <exeDir>/fonts/ (only register multi-weight
	// or variable fonts so a single regular-only face never flattens heading weights).
	dir := filepath.Join(exeDir, "fonts")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		low := strings.ToLower(name)
		if !strings.HasSuffix(low, ".ttf") && !strings.HasSuffix(low, ".otf") {
			continue
		}
		if data, err := os.ReadFile(filepath.Join(dir, name)); err == nil && len(data) > 0 {
			_ = ui.RegisterFont(data, "")
		}
	}
}

func main() {
	dbFlag := flag.String("db", "", "existing SQLite database to open")
	queryFlag := flag.String("query", "", "initial search query")
	settingsFlag := flag.Bool("settings", false, "open settings modal on launch")
	addFlag := flag.Bool("add", false, "open add part modal on launch")
	catFlag := flag.Int("cat", -1, "initial workbook index to select")
	syncFlag := flag.Bool("sync", false, "open sync modal on launch")
	flag.Parse()

	exeDir := executableDir()
	registerAppFonts(exeDir)
	initHeadingDict(exeDir)
	LoadExternalThemes(exeDir)
	mygo.App.SetPath(mygo.PathUserData, exeDir)
	dllPath := filepath.Join(exeDir, "mygo-sqlite3.dll")
	if fi, err := os.Stat(dllPath); (errors.Is(err, os.ErrNotExist) || (err == nil && fi.Size() == 0)) && len(embeddedSQLiteDLL) > 0 {
		_ = os.WriteFile(dllPath, embeddedSQLiteDLL, 0o666)
	}
	if fileExists(dllPath) {
		_ = os.Setenv("MYGO_SQLITE_LIBRARY", dllPath)
	}

	a := newApp(*dbFlag, *queryFlag, *settingsFlag)
	if *addFlag {
		a.openAdd()
	}
	if *catFlag >= 0 {
		a.workbookSel = *catFlag
		a.workbookSelSig.Set(*catFlag)
	}
	if *syncFlag {
		a.syncModalOpen = true
		a.syncOpenSig.Set(true)
		a.syncDryRunSig.Set(true)
	}

	mygo.App.WhenReady(func() {
		dbPath, err := resolveDatabase(*dbFlag, exeDir)
		if err != nil {
			a.loading = false
			a.loadingSig.Set(false)
			a.loadErrSig.Set(err.Error())
		}
		a.dbPath = dbPath
		win := mygo.NewWindow(mygo.WindowOptions{
			Title: "Masterlist", Width: 1360, Height: 860, MinWidth: 1020, MinHeight: 620,
			StateKey: "masterlist-native-window-v5", TitleBarStyle: mygo.TitleBarHidden,
			TitleBarHeight: 44, AutoHideMenuBar: true, Content: ui.View(a.view),
		})
		a.win, a.appReady = win, true
		a.applyWindowVibrancy()
		mygo.Theme.SetSource(mygo.ThemeSystem)
		a.applyTheme()
		mygo.Theme.OnUpdated(func() { win.Update(a.applyTheme) })
		if len(appIconBytes) > 0 {
			_ = win.SetIcon(appIconBytes)
		}
		win.OnClose(a.handleClose)
		win.OnFileDrop(a.handleWindowFileDrop)
		if runtime.GOOS == "darwin" {
			mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{{Role: mygo.RoleAppMenu}, {Role: mygo.RoleEditMenu}, {Role: mygo.RoleWindowMenu}}))
		}
		a.setupTray()
		a.startAutoSync()
		if a.loadErrSig.Peek() == "" {
			go a.loadData(win)
		}
		mygo.App.OnQuit(func() {
			a.quitting = true
			a.stopAutoSync()
			a.destroyTray()
			if a.store != nil {
				_ = a.store.Close()
			}
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func executableDir() string {
	dir := "."
	if exe, err := os.Executable(); err == nil {
		dir = filepath.Dir(exe)
	}
	if abs, err := filepath.Abs(dir); err == nil {
		return abs
	}
	return dir
}

func resolveDatabase(explicit, exeDir string) (string, error) {
	if explicit != "" {
		path, err := filepath.Abs(explicit)
		if err != nil {
			return "", err
		}
		if _, err := os.Stat(path); err != nil {
			return "", fmt.Errorf("指定的数据库文件不存在: %s", path)
		}
		return path, nil
	}
	for _, c := range []string{
		filepath.Join(exeDir, "data", "masterlist.db"),
		filepath.Join("data", "masterlist.db"),
		filepath.Join(exeDir, "masterlist.db"),
	} {
		if fileExists(c) {
			if abs, err := filepath.Abs(c); err == nil {
				return abs, nil
			}
			return c, nil
		}
	}
	dataDir := filepath.Join(exeDir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return "", fmt.Errorf("创建数据目录失败 (%s): %w", dataDir, err)
	}
	target := filepath.Join(dataDir, "masterlist.db")
	if fi, err := os.Stat(target); errors.Is(err, os.ErrNotExist) || (err == nil && fi.Size() == 0) {
		if len(seedDatabase) > 0 {
			if err := os.WriteFile(target, seedDatabase, 0o666); err != nil {
				return "", fmt.Errorf("释放内置数据库失败 (%s): %w", target, err)
			}
		}
	} else if err != nil {
		return "", fmt.Errorf("检查数据库文件失败 (%s): %w", target, err)
	}
	return target, nil
}
