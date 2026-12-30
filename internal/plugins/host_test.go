package plugins

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	lua "github.com/yuin/gopher-lua"

	"notes-tui/internal/core"
	"notes-tui/internal/export"
	"notes-tui/internal/storage"
)

// workshop réunit une vraie base et un dossier de plugins.
type workshop struct {
	t        *testing.T
	library  *core.Library
	location string
	exporter *export.Exporter
	host     *Host
}

func newWorkshop(t *testing.T) *workshop {
	t.Helper()
	database, err := storage.Open(context.Background(), filepath.Join(t.TempDir(), "notes.db"), make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	shop := &workshop{t: t, library: core.NewLibrary(database), location: filepath.Join(t.TempDir(), "plugins")}
	shop.renew()
	t.Cleanup(func() {
		shop.host.Stop()
		shop.library.Close()
	})
	return shop
}

// renew remplace l'hôte, comme au lancement suivant de l'application.
func (shop *workshop) renew() {
	if shop.host != nil {
		shop.host.Stop()
	}
	shop.exporter = export.NewExporter()
	shop.host = NewHost(shop.location, shop.exporter)
}

func (shop *workshop) write(name, source string) {
	shop.t.Helper()
	directory := filepath.Join(shop.location, name)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		shop.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, mainFileName), []byte(source), 0o600); err != nil {
		shop.t.Fatal(err)
	}
}

// load écrit un plugin, démarre l'hôte et donne l'accord.
func (shop *workshop) load(name, source string) {
	shop.t.Helper()
	shop.write(name, source)
	shop.host.Start(shop.library)
	if err := shop.host.Authorize(context.Background(), name); err != nil {
		shop.t.Fatal(err)
	}
}

func (shop *workshop) info(name string) core.PluginInfo {
	shop.t.Helper()
	for _, info := range shop.host.Plugins() {
		if info.Name == name {
			return info
		}
	}
	shop.t.Fatalf("plugin %s introuvable", name)
	return core.PluginInfo{}
}

func (shop *workshop) expectStatus(name string, expected core.PluginStatus) {
	shop.t.Helper()
	if info := shop.info(name); info.Status != expected {
		shop.t.Errorf("%s : %s (%s), attendu %s", name, info.Status.Label(), info.Error, expected.Label())
	}
}

func (shop *workshop) run(plugin, command string) (core.PluginOutcome, error) {
	return shop.host.Run(context.Background(), core.PluginCommand{Plugin: plugin, Name: command}, core.PluginPlace{})
}

func (shop *workshop) nextMessage() string {
	shop.t.Helper()
	select {
	case message := <-shop.host.Messages():
		return message
	case <-time.After(5 * time.Second):
		shop.t.Fatal("aucun message")
		return ""
	}
}

func (shop *workshop) expectNoMessage() {
	shop.t.Helper()
	select {
	case message := <-shop.host.Messages():
		shop.t.Errorf("message inattendu : %s", message)
	case <-time.After(100 * time.Millisecond):
	}
}

// commandSource déclare une seule commande, « essai ».
func commandSource(body string) string {
	return `notes.register_command{name = "essai", description = "Essai", run = function() ` + body + ` end}`
}

func TestWithoutPluginsNothingStarts(t *testing.T) {
	shop := newWorkshop(t)
	shop.host.Start(shop.library)
	if len(shop.host.Plugins()) != 0 || len(shop.host.Commands()) != 0 || shop.host.isHearingEvents {
		t.Error("quelque chose a démarré")
	}
}

func TestAPluginNeedsConsent(t *testing.T) {
	shop := newWorkshop(t)
	source := `notes.message("exécuté") ` + commandSource(`notes.message("bonjour")`)
	shop.write("salut", source)
	shop.host.Start(shop.library)
	shop.expectStatus("salut", core.PluginNeedsConsent)
	shop.expectNoMessage()
	if _, err := shop.run("salut", "essai"); err == nil {
		t.Error("une commande s'est exécutée sans accord")
	}

	if err := shop.host.Authorize(context.Background(), "salut"); err != nil {
		t.Fatal(err)
	}
	if message := shop.nextMessage(); message != "salut : exécuté" {
		t.Errorf("message %q", message)
	}
	outcome, err := shop.run("salut", "essai")
	if err != nil || outcome.Message != "bonjour" {
		t.Errorf("résultat %+v (%v)", outcome, err)
	}

	shop.renew() // L'accord est retenu d'un lancement à l'autre.
	shop.host.Start(shop.library)
	shop.expectStatus("salut", core.PluginActive)

	shop.nextMessage()
	shop.write("salut", source+" ")
	shop.renew()
	shop.host.Start(shop.library)
	shop.expectStatus("salut", core.PluginChanged)
	shop.expectNoMessage()
}

func TestARefusalIsRemembered(t *testing.T) {
	shop := newWorkshop(t)
	shop.load("salut", commandSource(""))
	if err := shop.host.Disable(context.Background(), "salut"); err != nil {
		t.Fatal(err)
	}
	if len(shop.host.Commands()) != 0 {
		t.Error("la commande est restée")
	}
	shop.write("salut", commandSource("return 1")) // Même modifié, il reste désactivé.
	shop.renew()
	shop.host.Start(shop.library)
	shop.expectStatus("salut", core.PluginDisabled)
}

func TestCodeChangedJustBeforeConsent(t *testing.T) {
	shop := newWorkshop(t)
	shop.write("salut", commandSource(""))
	shop.host.Start(shop.library)
	shop.write("salut", commandSource("return 1"))
	if err := shop.host.Authorize(context.Background(), "salut"); err == nil || !strings.Contains(err.Error(), "modifié") {
		t.Errorf("erreur %v", err)
	}
	shop.expectStatus("salut", core.PluginChanged)
	if err := shop.host.Authorize(context.Background(), "salut"); err != nil {
		t.Error(err)
	}
}

func TestUnusableDirectories(t *testing.T) {
	shop := newWorkshop(t)
	outside := filepath.Join(t.TempDir(), mainFileName)
	if err := os.WriteFile(outside, []byte("notes.message('dehors')"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"lien", "vide", "tube", "nom avec espaces", ".cache"} {
		if err := os.MkdirAll(filepath.Join(shop.location, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(shop.location, "lien", mainFileName)); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(shop.location, "tube", mainFileName), 0o600); err != nil {
		t.Fatal(err)
	}
	shop.write("enorme", strings.Repeat("-", maximumSourceSize+1))
	shop.write("nom avec espaces", "")

	shop.host.Start(shop.library)
	if count := len(shop.host.Plugins()); count != 5 {
		t.Errorf("%d plugins, attendu 5", count)
	}
	for _, info := range shop.host.Plugins() {
		shop.expectStatus(info.Name, core.PluginInvalid)
		if err := shop.host.Authorize(context.Background(), info.Name); err == nil {
			t.Errorf("%s a été autorisé", info.Name)
		}
	}
}

func TestErrorsNameTheirPlugin(t *testing.T) {
	shop := newWorkshop(t)
	shop.load("casse", commandSource(`local x = nil; x.y = 1`))
	if _, err := shop.run("casse", "essai"); err == nil || !strings.HasPrefix(err.Error(), "casse : main.lua:1:") {
		t.Errorf("erreur %v", err)
	}
	shop.expectStatus("casse", core.PluginActive)

	shop.write("syntaxe", "si vrai alors")
	shop.renew()
	shop.host.Start(shop.library)
	if err := shop.host.Authorize(context.Background(), "syntaxe"); err == nil {
		t.Error("une erreur de syntaxe est passée")
	}
	shop.expectStatus("syntaxe", core.PluginFailed)
	shop.expectStatus("casse", core.PluginActive)
}

func TestRunawayCommandsAreStopped(t *testing.T) {
	shop := newWorkshop(t)
	shop.load("lent", commandSource("while true do pcall(function() while true do end end) end")+
		` notes.register_command{name = "ok", description = "ok", run = function() notes.message("ok") end}`)
	shop.host.callTimeout = 100 * time.Millisecond
	if _, err := shop.run("lent", "essai"); !errors.Is(err, errTooSlow) {
		t.Errorf("erreur %v", err)
	}
	if outcome, err := shop.run("lent", "ok"); err != nil || outcome.Message != "ok" {
		t.Errorf("le plugin ne marche plus : %+v (%v)", outcome, err)
	}
}

func TestTooMuchMemoryStopsThePlugin(t *testing.T) {
	shop := newWorkshop(t)
	shop.load("glouton", commandSource(`local t = {} for i = 1, 1e9 do t[i] = ("x"):rep(1e6) .. i end`))
	if _, err := shop.run("glouton", "essai"); !errors.Is(err, errTooMuchMemory) {
		t.Errorf("erreur %v", err)
	}
	shop.expectStatus("glouton", core.PluginFailed)
}

// Une panique et un appel bloqué ne peuvent venir que d'un défaut de
// l'application ou de gopher-lua : ils sont provoqués ici directement.
func TestPanicsAndHangsAreContained(t *testing.T) {
	shop := newWorkshop(t)
	shop.load("defaut", commandSource("panique()"))
	target, err := shop.host.find("defaut")
	if err != nil {
		t.Fatal(err)
	}
	target.state.SetGlobal("panique", target.state.NewFunction(func(*lua.LState) int { panic("oups") }))
	if _, err := shop.run("defaut", "essai"); err == nil || !strings.Contains(err.Error(), "oups") {
		t.Errorf("erreur %v", err)
	}

	blocked := make(chan struct{})
	defer close(blocked)
	target.state.SetGlobal("panique", target.state.NewFunction(func(*lua.LState) int { <-blocked; return 0 }))
	shop.host.callTimeout = 50 * time.Millisecond
	if _, err := shop.run("defaut", "essai"); !errors.Is(err, errUnresponsive) {
		t.Errorf("erreur %v", err)
	}
	shop.expectStatus("defaut", core.PluginFailed)
}

func TestStopInterruptsARunningCommand(t *testing.T) {
	shop := newWorkshop(t)
	shop.load("lent", commandSource(`notes.set_data("debut", "1") while true do end`))
	finished := make(chan error, 1)
	go func() {
		_, err := shop.run("lent", "essai")
		finished <- err
	}()
	for {
		if _, exists, _ := shop.library.PluginData(context.Background(), "lent", "debut"); exists {
			break
		}
		time.Sleep(time.Millisecond)
	}
	start := time.Now()
	shop.host.Stop()
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("arrêt en %v", elapsed)
	}
	if err := <-finished; !errors.Is(err, context.Canceled) {
		t.Errorf("erreur %v", err)
	}
	if _, err := shop.run("lent", "essai"); err == nil {
		t.Error("une commande s'exécute après l'arrêt")
	}
}

func TestReadingAndChangingNotes(t *testing.T) {
	shop := newWorkshop(t)
	ctx := context.Background()
	notebookID, err := shop.library.CreateNotebook(ctx, "Travail")
	if err != nil {
		t.Fatal(err)
	}
	shop.load("scribe", commandSource(`
		local place = notes.current()
		assert(place.note_id == nil)
		local notebook = notes.notebooks()[1]
		assert(notebook.id == place.notebook_id and notebook.name == "Travail" and notebook.note_count == 0)
		local id = notes.create(notebook.id, "Titre", "corps")
		notes.save(id, "Nouveau titre", "nouveau corps")
		notes.set_priority(id, 3)
		local note = notes.read(id)
		assert(note.title == "Nouveau titre" and note.body == "nouveau corps" and note.priority == 3)
		assert(notes.list(notebook.id)[1].id == id)
		assert(notes.read(999) == nil)
		assert(not pcall(notes.create, 999, "Titre"))
		assert(not pcall(notes.set_priority, id, 9))
		assert(not pcall(notes.open, 999))
		assert(notes.delete == nil and notes.delete_note == nil)
		assert(notes.today():match("^%d%d%d%d%-%d%d%-%d%d$"))
		notes.open(id)`))
	var events []core.Event
	shop.library.Events.Subscribe(func(event core.Event) { events = append(events, event) })

	outcome, err := shop.host.Run(ctx, core.PluginCommand{Plugin: "scribe", Name: "essai"}, core.PluginPlace{NotebookID: notebookID})
	if err != nil {
		t.Fatal(err)
	}
	if note, err := shop.library.Note(ctx, outcome.OpenNote); err != nil || note.Title != "Nouveau titre" {
		t.Errorf("note %+v (%v)", note, err)
	}
	for _, event := range events {
		if !event.FromPlugin {
			t.Errorf("événement non marqué : %+v", event)
		}
	}
}

func TestEventsReachPlugins(t *testing.T) {
	shop := newWorkshop(t)
	shop.load("veilleur", `
		notes.on("note.created", function(event)
			notes.message(event.kind .. " " .. notes.read(event.note_id).title)
		end)
		notes.on("notebook.created", function() notes.create(1, "interdit") end)
		`+commandSource(`notes.create(1, "par un plugin")`))
	ctx := context.Background()
	notebookID, _ := shop.library.CreateNotebook(ctx, "Carnet")
	if message := shop.nextMessage(); !strings.Contains(message, "notes.create n'est pas permise ici") {
		t.Errorf("message %q", message)
	}
	if _, err := shop.library.CreateNote(ctx, notebookID, "Une note"); err != nil {
		t.Fatal(err)
	}
	if message := shop.nextMessage(); message != "veilleur : note.created Une note" {
		t.Errorf("message %q", message)
	}
	if _, err := shop.run("veilleur", "essai"); err != nil {
		t.Fatal(err)
	}
	shop.expectNoMessage()
}

func TestASlowHandlerDoesNotSlowSavingAndIsStopped(t *testing.T) {
	shop := newWorkshop(t)
	shop.load("lent", `notes.on("notebook.created", function() while true do end end)`)
	start := time.Now()
	for index := range eventCapacity {
		if _, err := shop.library.CreateNotebook(context.Background(), fmt.Sprint("Carnet ", index)); err != nil {
			t.Fatal(err)
		}
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("enregistrements ralentis : %v", elapsed)
	}
	if message := shop.nextMessage(); !strings.Contains(message, "trop lent") {
		t.Errorf("message %q", message)
	}
	shop.expectStatus("lent", core.PluginFailed)
}

func TestDataIsSeparateBetweenPlugins(t *testing.T) {
	shop := newWorkshop(t)
	source := commandSource(`
		notes.message(tostring(notes.get_data("compte")))
		notes.set_data("compte", (notes.get_data("compte") or 0) + 1)`)
	shop.write("deux", source)
	shop.load("un", source)
	if err := shop.host.Authorize(context.Background(), "deux"); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct{ plugin, expected string }{{"un", "nil"}, {"un", "1"}, {"deux", "nil"}, {"un", "2"}} {
		if outcome, err := shop.run(step.plugin, "essai"); err != nil || outcome.Message != step.expected {
			t.Errorf("%s : %q (%v), attendu %q", step.plugin, outcome.Message, err, step.expected)
		}
	}
}

func TestDeclarationsAreChecked(t *testing.T) {
	shop := newWorkshop(t)
	for name, source := range map[string]string{
		"sans-champ":    `notes.register_command{name = "a"}`,
		"nom-long":      `notes.register_command{name = ("a"):rep(41), description = "b", run = function() end}`,
		"controle":      `notes.register_command{name = "a\27[31m", description = "b", run = function() end}`,
		"double":        commandSource("") + commandSource(""),
		"evenement":     `notes.on("inconnu", function() end)`,
		"extension":     `notes.register_format{name = "x", extension = "/../x", render = function() end}`,
		"format-double": `notes.register_format{name = "markdown", extension = ".md", render = function() end}`,
		"trop-tot":      `notes.create(1, "a")`,
	} {
		shop.write(name, source)
	}
	shop.host.Start(shop.library)
	for _, info := range shop.host.Plugins() {
		if err := shop.host.Authorize(context.Background(), info.Name); err == nil {
			t.Errorf("%s a été accepté", info.Name)
		}
		shop.expectStatus(info.Name, core.PluginFailed)
	}
	if formats := shop.exporter.Formats(); len(formats) != 1 {
		t.Errorf("formats restants : %q", formats)
	}
}

func TestExportFormat(t *testing.T) {
	shop := newWorkshop(t)
	ctx := context.Background()
	notebookID, _ := shop.library.CreateNotebook(ctx, "Carnet")
	noteID, _ := shop.library.CreateNote(ctx, notebookID, "Titre")
	if err := shop.library.SaveNote(ctx, noteID, "Titre", "a & b"); err != nil {
		t.Fatal(err)
	}
	shop.load("html", `notes.register_format{name = "html", extension = ".html", render = function(note)
		return "<h1>" .. note.title .. "</h1>" .. note.body:gsub("&", "&amp;") .. note.notebook
	end}`)
	directory := t.TempDir()
	request := core.ExportRequest{NotebookIDs: []core.NotebookID{notebookID}, NoteIDs: []core.NoteID{noteID}, Directory: directory, Format: "html"}
	plan, err := shop.exporter.Plan(ctx, shop.library, request)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := shop.exporter.Write(ctx, shop.library, plan, func(int) {}); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(directory, "Titre.html"))
	if err != nil || string(content) != "<h1>Titre</h1>a &amp; bCarnet" {
		t.Errorf("contenu %q (%v)", content, err)
	}
	if err := shop.host.Disable(ctx, "html"); err != nil {
		t.Fatal(err)
	}
	if formats := shop.exporter.Formats(); len(formats) != 1 {
		t.Errorf("le format est resté : %q", formats)
	}
}
