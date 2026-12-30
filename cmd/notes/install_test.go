package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const installScript = "../../install.sh"

// installation est un dossier personnel jetable et une source de versions.
type installation struct {
	t           *testing.T
	home        string
	source      string
	environment []string
	program     string
}

func newInstallation(t *testing.T) *installation {
	t.Helper()
	root := t.TempDir()
	home := filepath.Join(root, "dossier personnel d'essai") // Avec espaces et apostrophe.
	source := filepath.Join(root, "les versions")
	for _, directory := range []string{home, source, filepath.Join(root, "tmp")} {
		if err := os.Mkdir(directory, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return &installation{
		t: t, home: home, source: source,
		environment: []string{"HOME=" + home, "PATH=/usr/bin:/bin", "TMPDIR=" + filepath.Join(root, "tmp"), "NOTES_SOURCE=" + source},
		program:     filepath.Join(home, ".local", "bin", "notes"),
	}
}

func (place *installation) run(arguments ...string) (string, error) {
	command := exec.Command("sh", append([]string{installScript}, arguments...)...)
	command.Env = place.environment
	output, err := command.CombinedOutput()
	return string(output), err
}

func (place *installation) expectSuccess(text string, arguments ...string) {
	place.t.Helper()
	output, err := place.run(arguments...)
	if err != nil || !strings.Contains(output, text) {
		place.t.Fatalf("%v (%v), %q attendu :\n%s", arguments, err, text, output)
	}
	place.expectNoLeftover()
}

func (place *installation) expectFailure(text string, arguments ...string) {
	place.t.Helper()
	output, err := place.run(arguments...)
	if err == nil || !strings.Contains(output, text) {
		place.t.Errorf("%v (%v), échec avec %q attendu :\n%s", arguments, err, text, output)
	}
	place.expectNoLeftover()
}

func (place *installation) expectNoLeftover() {
	place.t.Helper()
	for _, pattern := range []string{filepath.Join(filepath.Dir(place.program), ".notes*"), filepath.Join(filepath.Dir(place.home), "tmp", "*")} {
		if leftover, _ := filepath.Glob(pattern); len(leftover) > 0 {
			place.t.Errorf("fichiers restants : %v", leftover)
		}
	}
}

func (place *installation) expectInstalled(version string) {
	place.t.Helper()
	output, err := exec.Command(place.program, "-version").Output()
	if err != nil || strings.TrimSpace(string(output)) != "notes "+version {
		place.t.Errorf("version installée : %q (%v), attendu %s", output, err, version)
	}
}

// fakeProgram remplace le vrai programme : le script n'en demande que la
// version, et y cherche le nom du projet.
func fakeProgram(version string) string {
	return "#!/bin/sh\n# notes-tui/internal\necho notes " + version + "\n"
}

// publish remplace la version que propose la source.
func (place *installation) publish(version, program string) {
	place.t.Helper()
	var sums strings.Builder
	for _, architecture := range []string{"amd64", "arm64"} {
		folder := "notes-" + version + "-linux-" + architecture
		archive := makeArchive(place.t, folder+"/notes", program)
		writeFile(place.t, filepath.Join(place.source, folder+".tar.gz"), string(archive))
		fmt.Fprintf(&sums, "%x  %s.tar.gz\n", sha256.Sum256(archive), folder)
	}
	writeFile(place.t, filepath.Join(place.source, "SHA256SUMS"), sums.String())
}

func makeArchive(t *testing.T, name, content string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	compressed := gzip.NewWriter(&buffer)
	archive := tar.NewWriter(compressed)
	if err := archive.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(content))}); err != nil {
		t.Fatal(err)
	}
	if _, err := archive.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	archive.Close()
	compressed.Close()
	return buffer.Bytes()
}

func currentArchive(place *installation, version string) string {
	return filepath.Join(place.source, "notes-"+version+"-linux-"+runtime.GOARCH+".tar.gz")
}

func TestInstallThenUpdateThenUninstall(t *testing.T) {
	place := newInstallation(t)
	data := filepath.Join(place.home, ".local", "share", "notes", "notes.db")
	plugin := filepath.Join(place.home, ".config", "notes", "plugins", "essai", "main.lua")
	for _, path := range []string{data, plugin} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		writeFile(t, path, "intact")
	}

	place.publish("v0.1.0", fakeProgram("v0.1.0"))
	place.expectSuccess("n'est pas dans votre PATH")
	place.expectInstalled("v0.1.0")
	place.expectSuccess("notes v0.1.0 est déjà installé")

	place.publish("v0.2.0", fakeProgram("v0.2.0"))
	place.expectSuccess("notes v0.1.0 est remplacé par v0.2.0")
	place.expectInstalled("v0.2.0")
	place.expectFailure("v0.3.0 n'est pas disponible", "--version", "0.3.0")
	place.expectInstalled("v0.2.0")

	place.expectSuccess("est retiré", "--uninstall")
	if _, err := os.Stat(place.program); !os.IsNotExist(err) {
		t.Error("le programme est resté")
	}
	place.expectSuccess("n'est pas installé", "--uninstall")
	for _, path := range []string{data, plugin} {
		if content, err := os.ReadFile(path); err != nil || string(content) != "intact" {
			t.Errorf("%s : %q (%v)", path, content, err)
		}
	}
	if entries, _ := os.ReadDir(place.home); len(entries) != 2 {
		t.Errorf("le dossier personnel contient %v", entries)
	}
}

func TestPrefixAndPath(t *testing.T) {
	place := newInstallation(t)
	place.publish("v0.1.0", fakeProgram("v0.1.0"))
	prefix := filepath.Join(place.home, "un autre endroit")
	place.program = filepath.Join(prefix, "bin", "notes")
	place.environment = append(place.environment, "PREFIX="+prefix, "PATH=/usr/bin:/bin:"+filepath.Join(prefix, "bin"))
	place.expectSuccess("est installé")
	place.expectInstalled("v0.1.0")
	if output, _ := place.run(); strings.Contains(output, "PATH") {
		t.Errorf("remarque inutile sur le PATH :\n%s", output)
	}
	place.environment = append(place.environment, "PREFIX=relatif")
	place.expectFailure("chemin complet")
}

// Rien de ce qui échoue ne doit toucher à la version en place.
func TestProblemsLeaveTheInstalledVersionIntact(t *testing.T) {
	for name, scenario := range map[string]struct {
		expected string
		damage   func(*installation)
	}{
		"somme incorrecte": {"est abîmée", func(place *installation) {
			writeFile(place.t, currentArchive(place, "v0.2.0"), string(makeArchive(place.t, "autre", "contenu")))
		}},
		"archive tronquée": {"est abîmée", func(place *installation) {
			content, _ := os.ReadFile(currentArchive(place, "v0.2.0"))
			writeFile(place.t, currentArchive(place, "v0.2.0"), string(content[:len(content)/2]))
		}},
		"archive absente": {"a échoué", func(place *installation) { os.Remove(currentArchive(place, "v0.2.0")) }},
		"aucune version":  {"aucune version n'est disponible", func(place *installation) { os.Remove(filepath.Join(place.source, "SHA256SUMS")) }},
		"sommes vides":    {"pas d'archive", func(place *installation) { writeFile(place.t, filepath.Join(place.source, "SHA256SUMS"), "") }},
		"programme muet":  {"ne se lance pas", func(place *installation) { place.publish("v0.2.0", "#!/bin/sh\nexit 1\n") }},
		"mauvais numéro":  {"ne se lance pas", func(place *installation) { place.publish("v0.2.0", fakeProgram("v0.9.9")) }},
		"source sans https": {"https://", func(place *installation) {
			place.environment = append(place.environment, "NOTES_SOURCE=http://127.0.0.1:1")
		}},
		"architecture inconnue": {"riscv64 n'est pas prise en charge", func(place *installation) {
			fakeCommand(place, "uname", `[ "$1" = -s ] && echo Linux || echo riscv64`)
		}},
		"autre système": {"seul Linux", func(place *installation) { fakeCommand(place, "uname", "echo Darwin") }},
	} {
		t.Run(name, func(t *testing.T) {
			place := newInstallation(t)
			place.publish("v0.1.0", fakeProgram("v0.1.0"))
			place.expectSuccess("est installé")
			place.publish("v0.2.0", fakeProgram("v0.2.0"))
			scenario.damage(place)
			place.expectFailure(scenario.expected)
			place.expectInstalled("v0.1.0")
		})
	}
}

// fakeCommand place une commande devant celles du système.
func fakeCommand(place *installation, name, body string) {
	place.t.Helper()
	directory := place.t.TempDir()
	writeFile(place.t, filepath.Join(directory, name), "#!/bin/sh\n"+body+"\n")
	place.environment = append(place.environment, "PATH="+directory+":/usr/bin:/bin")
}

func TestAnotherProgramIsNeverReplaced(t *testing.T) {
	place := newInstallation(t)
	place.publish("v0.1.0", fakeProgram("v0.1.0"))
	if err := os.MkdirAll(filepath.Dir(place.program), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, place.program, "autre")
	place.expectFailure("est un autre programme")
	place.expectFailure("est un autre programme", "--uninstall")
	if content, _ := os.ReadFile(place.program); string(content) != "autre" {
		t.Errorf("programme remplacé : %q", content)
	}
}

func TestATruncatedScriptDoesNothing(t *testing.T) {
	place := newInstallation(t)
	place.publish("v0.1.0", fakeProgram("v0.1.0"))
	script, err := os.ReadFile(installScript)
	if err != nil {
		t.Fatal(err)
	}
	const lastLine = "main \"$@\"\n"
	if !bytes.HasSuffix(script, []byte("\n"+lastLine)) {
		t.Fatal("le script ne se termine pas par l'appel de sa fonction")
	}
	end := len(script) - len(lastLine) + len("mai")
	cuts := []int{end, end - 1, end - 2, end - 3, end - 4, end - 5}
	for cut := 0; cut < end; cut += 211 {
		cuts = append(cuts, cut)
	}
	for _, cut := range cuts {
		command := exec.Command("sh")
		command.Env = place.environment
		command.Stdin = bytes.NewReader(script[:cut])
		command.Run() // Une erreur de syntaxe est attendue.
		if entries, _ := os.ReadDir(place.home); len(entries) != 0 {
			t.Fatalf("coupé à %d octets, le script a écrit %v", cut, entries)
		}
	}
}

// Une source https réelle, rangée comme GitHub, avec curl puis avec wget.
func TestDownloadingOverHTTPS(t *testing.T) {
	for _, downloader := range []string{"curl", "wget"} {
		t.Run(downloader, func(t *testing.T) {
			if _, err := exec.LookPath(downloader); err != nil {
				t.Skip(downloader + " n'est pas installé")
			}
			place := newInstallation(t)
			place.publish("v0.1.0", fakeProgram("v0.1.0"))
			server := httptest.NewTLSServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
				directory, name := filepath.Split(request.URL.Path)
				switch directory {
				case "/latest/download/":
					http.Redirect(response, request, "/download/v0.1.0/"+name, http.StatusFound)
				case "/download/v0.1.0/":
					http.ServeFile(response, request, filepath.Join(place.source, name))
				case "/detour/latest/download/":
					http.Redirect(response, request, "http://127.0.0.1:1/"+name, http.StatusFound)
				default:
					http.NotFound(response, request)
				}
			}))
			defer server.Close()
			place.trust(server, downloader)

			place.environment = append(place.environment, "NOTES_SOURCE="+server.URL+"/detour")
			place.expectFailure("a échoué")
			place.environment = append(place.environment, "NOTES_SOURCE="+server.URL+"/vide")
			place.expectFailure("aucune version n'est disponible")
			place.environment = append(place.environment, "NOTES_SOURCE="+server.URL)
			place.expectFailure("v0.7.0 n'est pas disponible", "--version", "v0.7.0")
			place.expectSuccess("est installé")
			place.expectInstalled("v0.1.0")
		})
	}
}

// trust fait accepter le certificat du serveur, et ne laisse au script qu'un
// seul outil de téléchargement.
func (place *installation) trust(server *httptest.Server, downloader string) {
	place.t.Helper()
	directory := place.t.TempDir()
	certificate := filepath.Join(directory, "certificat.pem")
	writeFile(place.t, certificate, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})))
	settings := filepath.Join(directory, "wgetrc")
	writeFile(place.t, settings, "ca_certificate = "+certificate+"\n")

	tools := filepath.Join(directory, "bin")
	if err := os.Mkdir(tools, 0o700); err != nil {
		place.t.Fatal(err)
	}
	for _, name := range []string{downloader, "sh", "uname", "tar", "gzip", "sha256sum", "mktemp", "rm", "cp", "mv", "cat", "chmod", "mkdir", "grep", "tail"} {
		path, err := exec.LookPath(name)
		if err != nil {
			place.t.Skip(name + " n'est pas installé")
		}
		if err := os.Symlink(path, filepath.Join(tools, name)); err != nil {
			place.t.Fatal(err)
		}
	}
	place.environment = append(place.environment, "PATH="+tools, "CURL_CA_BUNDLE="+certificate, "WGETRC="+settings)
}

// Le vrai programme, préparé par « make release » puis installé.
func TestInstallingARealRelease(t *testing.T) {
	place := newInstallation(t)
	if output, err := runMake(t, "release", "DIST="+place.source, "VERSION=v9.8.7"); err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	for _, architecture := range []string{"amd64", "arm64"} {
		content, err := exec.Command("tar", "-tzf", filepath.Join(place.source, "notes-v9.8.7-linux-"+architecture+".tar.gz")).Output()
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"notes", "README.md", "LICENSE", "docs/plugins.md", "exemples/plugins/journal/main.lua", "licences/go.txt", "licences/github.com_yuin_gopher-lua.txt"} {
			if !strings.Contains(string(content), "/"+name+"\n") {
				t.Errorf("%s est absent de l'archive %s", name, architecture)
			}
		}
	}
	place.expectSuccess("notes v9.8.7 est installé")
	place.expectInstalled("v9.8.7")
}

func TestReleaseNeedsAVersion(t *testing.T) {
	destination := filepath.Join(t.TempDir(), "dist")
	for _, version := range []string{"", "0.1.0", "v1", "v1.2.3/..", "v1.2.3 x"} {
		if output, err := runMake(t, "release", "DIST="+destination, "VERSION="+version); err == nil || !strings.Contains(output, "VERSION=v0.1.0") {
			t.Errorf("%q accepté :\n%s", version, output)
		}
	}
	if _, err := os.Stat(destination); !os.IsNotExist(err) {
		t.Error("un dossier a été créé")
	}
}
