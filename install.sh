#!/bin/sh
# Installe, met à jour ou retire « notes », pour Linux.
#
#   sh install.sh                    installer, ou mettre à jour
#   sh install.sh --version v0.1.0   installer cette version
#   sh install.sh --uninstall        retirer le programme
#
# Variables d'environnement :
#   PREFIX         le programme va dans $PREFIX/bin (par défaut ~/.local/bin)
#   NOTES_SOURCE   autre source que GitHub, pour des essais : une adresse
#                  https rangée comme les releases de GitHub, ou un dossier
#                  local qui contient les archives et SHA256SUMS
#
# Ce script n'utilise jamais sudo, ne modifie aucun réglage du shell, et ne
# touche ni aux notes ni aux plugins.

REPOSITORY="etic4/notes-tui"

# Tout est dans une fonction, appelée à la dernière ligne : un script coupé
# pendant son téléchargement ne fait rien.
main() {
	set -eu
	source=${NOTES_SOURCE:-https://github.com/$REPOSITORY/releases}
	requested_version=""
	action=install
	work=""
	staged=""

	read_options "$@"
	find_destination
	if [ "$action" = uninstall ]; then
		uninstall
		return
	fi

	check_system
	trap clean_up EXIT
	trap 'exit 1' HUP INT TERM
	work=$(mktemp -d)
	find_version
	if [ "$(installed_version)" = "$version" ]; then
		echo "notes $version est déjà installé dans $bin."
		return
	fi
	fetch_archive
	stage_program
	replace_program
	check_path
}

fail() {
	echo "Erreur : $*" >&2
	exit 1
}

clean_up() {
	[ -z "$work" ] || rm -rf "$work"
	[ -z "$staged" ] || rm -f "$staged"
}

read_options() {
	while [ $# -gt 0 ]; do
		case $1 in
		--version)
			[ $# -ge 2 ] || fail "--version demande un numéro, par exemple v0.1.0"
			requested_version=v${2#v}
			is_version "$requested_version" || fail "« $2 » n'est pas un numéro de version"
			shift
			;;
		--uninstall) action=uninstall ;;
		-h | --help)
			echo "Usage : sh install.sh [--version v0.1.0] [--uninstall]"
			echo "PREFIX=/chemin change la destination, ~/.local par défaut."
			exit 0
			;;
		*) fail "option inconnue : $1" ;;
		esac
		shift
	done
}

# is_version protège aussi les adresses et les noms de fichiers.
is_version() {
	case $1 in
	*[!0-9A-Za-z.-]*) return 1 ;;
	v[0-9]*.[0-9]*.[0-9]*) return 0 ;;
	*) return 1 ;;
	esac
}

find_destination() {
	if [ -z "${PREFIX:-}" ]; then
		[ -n "${HOME:-}" ] || fail "HOME n'est pas défini : indiquez PREFIX=/chemin"
		PREFIX=$HOME/.local
	fi
	case $PREFIX in
	/*) ;;
	*) fail "PREFIX doit être un chemin complet, qui commence par /" ;;
	esac
	bin=${PREFIX%/}/bin
	target=$bin/notes
	[ ! -d "$target" ] || fail "$target est un dossier"
	# Un autre programme peut porter ce nom : il ne faut pas l'écraser.
	if [ -e "$target" ] && ! grep -q "notes-tui/internal" "$target"; then
		fail "$target est un autre programme. Rien n'a été modifié"
	fi
}

check_system() {
	[ "$(uname -s)" = Linux ] || fail "seul Linux est pris en charge"
	machine=$(uname -m)
	case $machine in
	x86_64 | amd64) architecture=amd64 ;;
	aarch64 | arm64) architecture=arm64 ;;
	*) fail "l'architecture $machine n'est pas prise en charge (x86_64 et aarch64 seulement)" ;;
	esac
	for tool in tar gzip sha256sum mktemp; do
		command -v "$tool" >/dev/null || fail "la commande $tool est nécessaire"
	done
	case $source in
	https://*)
		command -v curl >/dev/null || command -v wget >/dev/null || fail "curl ou wget est nécessaire"
		;;
	/*) ;;
	*) fail "NOTES_SOURCE doit commencer par https:// ou être un dossier local" ;;
	esac
}

# --- Téléchargement ---

# download renvoie 0 si le fichier est là, 44 s'il n'existe pas, 1 sinon.
download() {
	case $source in
	/*) [ -f "$1" ] || return 44; cp -- "$1" "$2" ;;
	*)
		if command -v curl >/dev/null; then
			download_with_curl "$1" "$2"
		else
			download_with_wget "$1" "$2"
		fi
		;;
	esac
}

download_with_curl() {
	code=$(curl --proto '=https' --proto-redir '=https' --tlsv1.2 -sSL \
		--connect-timeout 20 -o "$2" -w '%{http_code}' "$1") || return 1
	case $code in
	200) return 0 ;;
	404) return 44 ;;
	*) echo "Réponse $code de $1" >&2; return 1 ;;
	esac
}

# wget ne sait pas refuser une redirection vers http : son journal est relu.
download_with_wget() {
	result=0
	LC_ALL=C wget -S -T 20 -O "$2" "$1" 2>"$work/journal" || result=1
	if grep -qi '^ *location: *http:' "$work/journal"; then
		echo "Redirection sans https refusée" >&2
		return 1
	fi
	[ $result -ne 0 ] || return 0
	if grep -q 'HTTP/[0-9.]* 404' "$work/journal"; then
		return 44
	fi
	tail -n 3 "$work/journal" >&2
	return 1
}

# release_address donne l'adresse d'un fichier. Un dossier local contient
# directement les fichiers d'une seule version.
release_address() {
	case $source in
	/*) echo "$source/$2" ;;
	*)
		if [ "$1" = latest ]; then
			echo "$source/latest/download/$2"
		else
			echo "$source/download/$1/$2"
		fi
		;;
	esac
}

# find_version lit SHA256SUMS, qui nomme l'archive de chaque architecture.
find_version() {
	result=0
	download "$(release_address "${requested_version:-latest}" SHA256SUMS)" "$work/SHA256SUMS" || result=$?
	if [ $result -eq 44 ] && [ -n "$requested_version" ]; then
		fail "la version $requested_version n'est pas disponible"
	elif [ $result -eq 44 ]; then
		fail "aucune version n'est disponible pour le moment. Voir https://github.com/$REPOSITORY"
	elif [ $result -ne 0 ]; then
		fail "le téléchargement a échoué. Rien n'a été modifié"
	fi

	archive=""
	while read -r sum name; do
		case $name in
		notes-v*-linux-$architecture.tar.gz)
			[ -z "$archive" ] || fail "SHA256SUMS nomme deux archives pour $architecture"
			archive=$name
			expected_sum=$sum
			;;
		esac
	done <"$work/SHA256SUMS"
	[ -n "$archive" ] || fail "cette version n'a pas d'archive pour $architecture"

	folder=${archive%.tar.gz}
	version=${folder#notes-}
	version=${version%-linux-"$architecture"}
	is_version "$version" || fail "SHA256SUMS est illisible"
	if [ -n "$requested_version" ] && [ "$requested_version" != "$version" ]; then
		fail "la version $requested_version n'est pas disponible"
	fi
}

fetch_archive() {
	echo "Téléchargement de notes $version pour $architecture…"
	download "$(release_address "$version" "$archive")" "$work/$archive" ||
		fail "le téléchargement a échoué. Rien n'a été modifié"
	actual_sum=$(sha256sum <"$work/$archive")
	actual_sum=${actual_sum%% *}
	[ "$actual_sum" = "$expected_sum" ] ||
		fail "l'archive est abîmée : sa somme SHA-256 n'est pas celle attendue. Rien n'a été modifié"
}

# --- Installation ---

installed_version() {
	[ -x "$target" ] || return 0
	installed=$("$target" -version 2>/dev/null) || return 0
	echo "${installed#notes }"
}

# stage_program prépare le nouveau programme à côté de l'ancien et le lance
# une fois. L'ancien reste en place jusqu'au bout.
stage_program() {
	tar -xzf "$work/$archive" -C "$work" "$folder/notes" ||
		fail "l'archive est illisible. Rien n'a été modifié"
	mkdir -p "$bin" || fail "impossible de créer $bin"
	staged=$(mktemp "$bin/.notes.XXXXXX") || fail "impossible d'écrire dans $bin"
	cat "$work/$folder/notes" >"$staged" || fail "impossible d'écrire dans $bin"
	chmod 755 "$staged"
	[ "$("$staged" -version 2>/dev/null)" = "notes $version" ] ||
		fail "le nouveau programme ne se lance pas ici. Rien n'a été modifié"
}

replace_program() {
	previous=$(installed_version)
	# Dans un même dossier, ce remplacement se fait d'un seul coup.
	mv -f "$staged" "$target" || fail "impossible de remplacer $target"
	staged=""
	if [ -n "$previous" ]; then
		echo "notes $previous est remplacé par $version dans $bin."
	else
		echo "notes $version est installé dans $bin."
	fi
}

check_path() {
	case :${PATH:-}: in
	*:"$bin":*)
		found=$(command -v notes || true)
		if [ -n "$found" ] && [ "$found" != "$target" ]; then
			echo "Attention : la commande notes lance pour l'instant $found."
		fi
		;;
	*)
		echo
		echo "$bin n'est pas dans votre PATH. Ajoutez cette ligne à ~/.profile, ou au"
		echo "fichier de réglages de votre shell, puis ouvrez un nouveau terminal :"
		echo
		echo "  export PATH=\"$bin:\$PATH\""
		;;
	esac
}

uninstall() {
	if [ -e "$target" ] || [ -L "$target" ]; then
		rm -f "$target" || fail "impossible de retirer $target"
		echo "$target est retiré."
	else
		echo "notes n'est pas installé dans $bin."
	fi
	echo "Rien d'autre n'est effacé. Par défaut :"
	echo "  vos notes sont dans ${XDG_DATA_HOME:-${HOME:-~}/.local/share}/notes"
	echo "  vos plugins sont dans ${XDG_CONFIG_HOME:-${HOME:-~}/.config}/notes/plugins"
}

main "$@"
