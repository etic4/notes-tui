#!/bin/sh
# Prépare les archives d'une version. « make release VERSION=v0.1.0 » appelle
# ce script. Rien n'est publié.
#
# Les archives sont reproductibles : le même commit, la même version de Go et
# les mêmes outils donnent les mêmes octets.
set -eu

version=$1
destination=$2

if ! printf '%s\n' "$version" | grep -Eqx 'v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?'; then
	echo "Numéro de version attendu, par exemple : make release VERSION=v0.1.0" >&2
	exit 1
fi
if [ -n "$(git status --porcelain)" ]; then
	echo "Attention : des modifications ne sont pas dans un commit." >&2
fi

mkdir -p "$destination"
destination=$(cd "$destination" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# Toutes les dates viennent du commit.
commit_date=$(git log -1 --format=%ct)

# La licence de chaque bibliothèque incluse doit accompagner le programme.
copy_licenses() {
	mkdir -p "$1"
	GOARCH=$2 go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' ./cmd/notes |
		sort -u >"$work/modules"
	while read -r module directory; do
		[ -n "$module" ] || continue
		target=$1/$(printf '%s' "$module" | tr / _).txt
		cat "$directory"/LICENSE* >"$target"
		if [ -f "$directory/PATENTS" ]; then
			cat "$directory/PATENTS" >>"$target"
		fi
	done <"$work/modules"
	cat "$(go env GOROOT)/LICENSE" "$(go env GOROOT)/PATENTS" >"$1/go.txt"
	cat >"$1/LISEZMOI.txt" <<-'TEXTE'
		Le programme contient les bibliothèques dont les licences sont dans ce
		dossier, et la bibliothèque standard de Go (go.txt).

		Il contient aussi SQLite, qui est dans le domaine public :
		https://sqlite.org/copyright.html
	TEXTE
}

build_archive() {
	architecture=$1
	name=notes-$version-linux-$architecture
	folder=$work/$name
	mkdir -p "$folder"
	GOOS=linux GOARCH=$architecture go build -trimpath -buildvcs=false \
		-ldflags="-s -w -X main.version=$version" -o "$folder/notes" ./cmd/notes
	cp README.md "$folder/"
	cp -R docs exemples "$folder/"
	if [ -f LICENSE ]; then
		cp LICENSE "$folder/"
	fi
	copy_licenses "$folder/licences" "$architecture"

	tar -C "$work" --sort=name --mtime="@$commit_date" --owner=0 --group=0 --numeric-owner \
		--mode='u=rwX,go=rX' --format=ustar -cf "$work/$name.tar" "$name"
	gzip -n -9 -c "$work/$name.tar" >"$work/$name.tar.gz"
}

for architecture in amd64 arm64; do
	build_archive "$architecture"
done

# Les archives d'une version précédente ne doivent pas se mêler à celles-ci.
rm -f "$destination"/notes-v*-linux-*.tar.gz "$destination/SHA256SUMS"
(cd "$work" && sha256sum notes-*.tar.gz >SHA256SUMS)
mv "$work"/notes-*.tar.gz "$work/SHA256SUMS" "$destination/"
echo "Prêt dans $destination :"
cat "$destination/SHA256SUMS"
