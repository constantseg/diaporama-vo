#!/bin/bash
# Diaporama VO : installation sur Raspberry Pi (Raspberry Pi OS 12 ou 13, Lite ou bureau).
#
#   curl -fsSL https://github.com/constantseg/diaporama-vo/releases/latest/download/installer.sh | sudo bash
#
# Relancer la même commande met à jour ou répare l'installation. Les données
# (annonces, publicités, réglages) ne sont jamais effacées.
set -euo pipefail

DEPOT="constantseg/diaporama-vo"
VERSION="__VERSION__" # fixée à la publication de chaque version
PORT=8642
PREFIXE=/opt/diaporama-vo
DONNEES=/var/lib/diaporama-vo
ADRESSE="http://127.0.0.1:$PORT"

NETBIRD_CLE=""
NETBIRD_URL=""
NOM=""
ESSAI=0
REDEMARRER=1

aide() {
	cat <<'FIN'
Installe Diaporama VO sur ce Raspberry Pi : l'appli, l'affichage plein écran
au démarrage et, si demandé, l'accès à distance par NetBird.

Usage : curl -fsSL https://github.com/constantseg/diaporama-vo/releases/latest/download/installer.sh | sudo bash -s -- [options]

Options :
  --netbird CLE         rejoindre NetBird avec cette clé d'installation (tableau de bord
                        NetBird, Setup Keys ; à usage unique de préférence)
  --netbird-url URL     serveur NetBird auto-hébergé (par défaut : NetBird Cloud)
  --nom NOM             nom du Pi sur le réseau, par exemple diaporama-garage
  --version V           installer cette version (par exemple 2026.12.01-1) au lieu de la dernière
  --essai               vérifier la machine et télécharger la version, sans rien installer
  --sans-redemarrage    ne pas redémarrer tout seul quand c'est nécessaire
  --aide                afficher cette aide
FIN
}

titre() { printf '\n\033[1m%s\033[0m\n' "$*"; }
info() { printf '  %s\n' "$*"; }
attention() { printf '  \033[33mAttention :\033[0m %s\n' "$*"; }
echec() {
	printf '\n\033[31mÉchec :\033[0m %s\n' "$*" >&2
	exit 1
}

# --- Options -------------------------------------------------------------------

while [ $# -gt 0 ]; do
	case "$1" in
	--netbird) NETBIRD_CLE="${2:-}"; shift 2 || echec "--netbird attend une clé" ;;
	--netbird-url) NETBIRD_URL="${2:-}"; shift 2 || echec "--netbird-url attend une adresse" ;;
	--nom) NOM="${2:-}"; shift 2 || echec "--nom attend un nom" ;;
	--version) VERSION="${2:-}"; VERSION="${VERSION#v}"; shift 2 || echec "--version attend un numéro" ;;
	--essai) ESSAI=1; shift ;;
	--sans-redemarrage) REDEMARRER=0; shift ;;
	--aide | -h | --help) aide; exit 0 ;;
	*) aide >&2; echec "option inconnue : $1" ;;
	esac
done

if [ -n "$NETBIRD_CLE" ] && ! [[ "$NETBIRD_CLE" =~ ^[0-9A-Fa-f]{8}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{12}$ ]]; then
	echec "« $NETBIRD_CLE » n'est pas une clé NetBird.
  Une clé ressemble à 1A2B3C4D-1A2B-1A2B-1A2B-1A2B3C4D5E6F : crée-la dans le tableau de bord
  NetBird (Setup Keys), ou relance sans --netbird pour installer sans accès à distance."
fi
if [ -n "$NOM" ] && ! [[ "$NOM" =~ ^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$ ]]; then
	echec "« $NOM » n'est pas un nom de machine valable (minuscules, chiffres et tirets)."
fi
if [ "$VERSION" = "__VERSION__" ]; then
	echec "ce fichier n'a pas de numéro de version. Utilise l'installateur publié :
  curl -fsSL https://github.com/$DEPOT/releases/latest/download/installer.sh | sudo bash
  ou indique une version avec --version."
fi
[ "$ESSAI" -eq 1 ] || [ "$(id -u)" -eq 0 ] || echec "lance l'installation avec sudo."

# --- Machine -------------------------------------------------------------------

titre "Diaporama VO $VERSION"

MODELE="ordinateur $(uname -m)"
[ -r /proc/device-tree/model ] && MODELE="$(tr -d '\0' </proc/device-tree/model)"
RAM_MO=$(awk '/MemTotal/ { printf "%d", $2 / 1024 }' /proc/meminfo)
# Dans un sous-shell : /etc/os-release définit aussi une variable VERSION.
OS_NOM=$(. /etc/os-release && echo "${PRETTY_NAME:-inconnu}")
OS_CODE=$(. /etc/os-release && echo "${VERSION_CODENAME:-}")
info "Machine : $MODELE, $RAM_MO Mo de mémoire"
info "Système : $OS_NOM ($(dpkg --print-architecture))"

case "$(dpkg --print-architecture)" in
arm64) ARCH=linux-arm64 ;;
amd64) ARCH=linux-amd64 ;;
armhf)
	[ "$(uname -m)" = "armv6l" ] && echec "ce modèle (ARMv6 : Pi 1, Pi Zero) est trop ancien pour Chromium."
	ARCH=linux-armv7
	attention "système 32 bits : la version 64 bits de Raspberry Pi OS est conseillée."
	;;
*) echec "architecture $(dpkg --print-architecture) non prise en charge." ;;
esac
case "$OS_CODE" in
bookworm | trixie) ;;
*) attention "système non testé (${OS_CODE:-inconnu}) : Raspberry Pi OS 12 (Bookworm) ou 13 (Trixie) attendu." ;;
esac
[ "$RAM_MO" -lt 700 ] && attention "moins de 1 Go de mémoire : Chromium risque d'être trop lourd."
for f in /boot/firmware/config.txt /boot/config.txt; do
	if [ -f "$f" ]; then
		grep -Eq '^dtoverlay=vc4-(f)?kms-v3d' "$f" || attention "le pilote graphique vc4-kms-v3d n'est pas activé dans $f : l'affichage risque d'être lent."
		break
	fi
done

# --- Téléchargement --------------------------------------------------------------

titre "[1/6] Téléchargement de la version $VERSION"
TEMP=$(mktemp -d)
trap 'rm -rf "$TEMP"' EXIT
BASE="https://github.com/$DEPOT/releases/download/v$VERSION"
for f in "diaporama-vo-$ARCH" SHA256SUMS; do
	curl -fsSL --retry 3 -o "$TEMP/$f" "$BASE/$f" || echec "impossible de télécharger $BASE/$f"
done
(cd "$TEMP" && grep " diaporama-vo-$ARCH\$" SHA256SUMS | sha256sum -c --quiet -) ||
	echec "le fichier téléchargé ne correspond pas à son empreinte (SHA256SUMS) : téléchargement abîmé ou modifié."
chmod 0755 "$TEMP/diaporama-vo-$ARCH"
info "Empreinte SHA-256 vérifiée."

if [ "$ESSAI" -eq 1 ]; then
	if [ "$ARCH" = "linux-$(dpkg --print-architecture | sed 's/armhf/armv7/')" ]; then
		"$TEMP/diaporama-vo-$ARCH" -h 2>&1 | head -n 3 | sed 's/^/  /' || true
	fi
	titre "Essai terminé : rien n'a été installé."
	exit 0
fi

# --- Paquets -----------------------------------------------------------------------

titre "[2/6] Paquets du système (5 à 15 minutes la première fois sur un Pi 3)"
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
# Raspberry Pi OS 12 nomme le navigateur chromium-browser, la 13 chromium.
NAVIGATEUR=chromium
LC_ALL=C apt-cache policy chromium-browser 2>/dev/null | grep -q 'Candidate: [0-9]' && NAVIGATEUR=chromium-browser
apt-get install -y -qq "$NAVIGATEUR" cage curl ca-certificates kbd grim wlr-randr v4l-utils fonts-dejavu-core >/dev/null
info "Installés : $NAVIGATEUR, cage (affichage plein écran), outils d'écran (grim, wlr-randr, CEC)."

# --- Utilisateurs et programme ------------------------------------------------------------------

titre "[3/6] Programme et comptes"
# diaporama : fait tourner l'appli, sans droits ; kiosque : affiche le diaporama à l'écran.
id diaporama >/dev/null 2>&1 || useradd --system --home-dir "$DONNEES" --no-create-home --shell /usr/sbin/nologin diaporama
id kiosque >/dev/null 2>&1 || useradd --create-home --shell /usr/sbin/nologin --comment "Écran du diaporama" kiosque
for g in video render input audio; do
	getent group "$g" >/dev/null && usermod -aG "$g" kiosque
done

mkdir -p "$PREFIXE/versions/$VERSION"
install -m 0755 "$TEMP/diaporama-vo-$ARCH" "$PREFIXE/versions/$VERSION/diaporama-vo"
ANCIENNE=""
[ -L "$PREFIXE/actuelle" ] && ANCIENNE="$(readlink "$PREFIXE/actuelle")"

# Les scripts sont écrits à côté puis renommés : un script en cours d'exécution (le kiosque,
# ou systeme.sh qui lance cette mise à jour) garde son ancienne version jusqu'à la fin.
cat >"$PREFIXE/kiosque.sh.tmp" <<'FIN'
#!/bin/sh
# Lancé par cage (service diaporama-ecran) : attend que l'appli réponde, règle la définition
# de l'écran, puis ouvre le diaporama en plein écran. Profil du navigateur en mémoire.
ADRESSE="http://127.0.0.1:__PORT__"
i=0
until curl -fs -o /dev/null "$ADRESSE/api/version"; do
	i=$((i + 1))
	[ "$i" -ge 120 ] && break
	sleep 1
done

# Définition choisie dans l'administration ; vide = automatique.
voulue() {
	curl -fs "$ADRESSE/api/ecran" | sed -n 's/.*"resolution":"\([0-9x]*\)".*/\1/p'
}
# Automatique : la définition de l'écran, pour une image nette, sans dépasser 1920x1080
# (une télé 4K demanderait quatre fois plus de points pour une image vue de loin).
mode_auto() {
	prefere=$(wlr-randr 2>/dev/null | awk '/preferred/ { print $1; exit }')
	largeur=${prefere%%x*}
	if [ "${largeur:-0}" -gt 1920 ] 2>/dev/null && wlr-randr | grep -q " 1920x1080 px"; then
		echo 1920x1080
	fi
}
appliquer() {
	sortie=$(wlr-randr 2>/dev/null | awk 'NR == 1 { print $1 }')
	[ -n "$sortie" ] || return 0
	mode=${1:-$(mode_auto)}
	if [ -n "$mode" ] && wlr-randr | grep -q " $mode px"; then
		wlr-randr --output "$sortie" --mode "$mode"
	else
		wlr-randr --output "$sortie" --preferred
	fi
}
courante=$(voulue)
appliquer "$courante"

NAV=$(command -v chromium || command -v chromium-browser)
"$NAV" --kiosk --ozone-platform=wayland \
	--noerrdialogs --disable-infobars --no-first-run --disable-session-crashed-bubble \
	--disable-features=Translate,TranslateUI,MediaRouter --check-for-update-interval=31536000 \
	--autoplay-policy=no-user-gesture-required --password-store=basic \
	--user-data-dir="${XDG_RUNTIME_DIR:-/tmp}/chromium" --disk-cache-size=33554432 \
	"$ADRESSE/diaporama?ecran=borne" &
NAV_PID=$!

# Toutes les 20 secondes : la définition a-t-elle changé dans l'administration ?
while kill -0 "$NAV_PID" 2>/dev/null; do
	sleep 20
	v=$(voulue)
	if [ "$v" != "$courante" ]; then
		appliquer "$v"
		courante="$v"
	fi
done
wait "$NAV_PID"
FIN
sed -i "s/__PORT__/$PORT/" "$PREFIXE/kiosque.sh.tmp"
chmod 0755 "$PREFIXE/kiosque.sh.tmp"
mv -f "$PREFIXE/kiosque.sh.tmp" "$PREFIXE/kiosque.sh"

# Thème de curseur invisible pour l'écran : aucune flèche, même avant que la page soit chargée.
# Chaque curseur est un fichier Xcursor (format décrit dans Xcursor(3)) : une image de 1 × 1 point
# entièrement transparente, taille nominale 24.
THEME=/usr/share/icons/diaporama-invisible
mkdir -p "$THEME/cursors"
printf '[Icon Theme]\nName=diaporama-invisible\nComment=Curseur invisible pour le diaporama\n' >"$THEME/index.theme"
printf 'Xcur\020\000\000\000\000\000\001\000\001\000\000\000\002\000\375\377\030\000\000\000\034\000\000\000\044\000\000\000\002\000\375\377\030\000\000\000\001\000\000\000\001\000\000\000\001\000\000\000\000\000\000\000\000\000\000\000\000\000\000\000\000\000\000\000' >"$THEME/cursors/default"
for nom in left_ptr arrow top_left_arrow text xterm pointer hand1 hand2 watch wait progress left_ptr_watch \
	crosshair grab grabbing move all-scroll not-allowed col-resize row-resize ew-resize ns-resize; do
	ln -sfn default "$THEME/cursors/$nom"
done
info "Programme dans $PREFIXE/versions/$VERSION, données dans $DONNEES."

# --- Services --------------------------------------------------------------------------

titre "[4/6] Démarrage automatique"
cat >/etc/systemd/system/diaporama-vo.service <<FIN
[Unit]
Description=Diaporama VO (administration et diaporama)
After=network-online.target
Wants=network-online.target

[Service]
User=diaporama
Group=diaporama
ExecStart=$PREFIXE/actuelle/diaporama-vo -sans-navigateur -port $PORT -donnees $DONNEES -demandes /run/diaporama-vo
StateDirectory=diaporama-vo
StateDirectoryMode=0750
# Demandes au service root (redémarrage) ; /run est vidé à chaque démarrage.
RuntimeDirectory=diaporama-vo
RuntimeDirectoryMode=0750
RuntimeDirectoryPreserve=yes
Restart=always
RestartSec=3
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes
PrivateDevices=yes
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectControlGroups=yes
RestrictSUIDSGID=yes
LockPersonality=yes
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX AF_NETLINK

[Install]
WantedBy=multi-user.target
FIN

# Session graphique de l'écran, ouverte sans mot de passe pour le compte kiosque (pas de shell).
# Actions demandées depuis l'administration, exécutées par root : liste fermée.
cat >"$PREFIXE/systeme.sh.tmp" <<'FIN'
#!/bin/sh
# Lancé par diaporama-systeme.path quand l'appli dépose une demande dans /run/diaporama-vo.
# Chaque demande est effacée avant d'être exécutée ; une action hors liste est ignorée.
for demande in /run/diaporama-vo/demande-*; do
	[ -f "$demande" ] || continue
	action=${demande##*/demande-}
	rm -f -- "$demande"
	case "$action" in
	redemarrer)
		logger -t diaporama-vo "redémarrage demandé depuis l'administration"
		systemctl reboot
		;;
	relancer-ecran)
		logger -t diaporama-vo "relance de l'affichage demandée depuis l'administration"
		systemctl restart diaporama-ecran.service
		;;
	mettre-a-jour)
		# L'installateur de la dernière version, vérifié avec son empreinte, comme à la main.
		logger -t diaporama-vo "mise à jour demandée depuis l'administration"
		dossier=$(mktemp -d)
		base=https://github.com/constantseg/diaporama-vo/releases/latest/download
		if curl -fsSL --retry 3 -o "$dossier/installer.sh" "$base/installer.sh" &&
			curl -fsSL --retry 3 -o "$dossier/SHA256SUMS" "$base/SHA256SUMS" &&
			(cd "$dossier" && grep ' installer.sh$' SHA256SUMS | sha256sum -c --quiet -); then
			bash "$dossier/installer.sh" --sans-redemarrage ||
				logger -t diaporama-vo "la mise à jour a échoué : journalctl -u diaporama-systeme"
		else
			logger -t diaporama-vo "mise à jour impossible : installateur introuvable ou empreinte fausse"
		fi
		rm -rf -- "$dossier"
		;;
	*)
		logger -t diaporama-vo "action inconnue ignorée : $action"
		;;
	esac
done
FIN
chmod 0755 "$PREFIXE/systeme.sh.tmp"
mv -f "$PREFIXE/systeme.sh.tmp" "$PREFIXE/systeme.sh"

cat >/etc/systemd/system/diaporama-systeme.path <<'FIN'
[Unit]
Description=Diaporama VO : surveille les demandes de l'administration

[Path]
PathExistsGlob=/run/diaporama-vo/demande-*

[Install]
WantedBy=multi-user.target
FIN

cat >/etc/systemd/system/diaporama-systeme.service <<FIN
[Unit]
Description=Diaporama VO : exécute les demandes de l'administration (redémarrage)

[Service]
Type=oneshot
ExecStart=$PREFIXE/systeme.sh
# Une mise à jour (téléchargement, paquets) peut dépasser les 90 secondes par défaut.
TimeoutStartSec=30min
FIN

cat >/etc/pam.d/diaporama-ecran <<'FIN'
auth     required pam_unix.so nullok
account  required pam_unix.so
session  required pam_unix.so
session  required pam_systemd.so
FIN

cat >/etc/systemd/system/diaporama-ecran.service <<FIN
[Unit]
Description=Diaporama VO : affichage plein écran (cage + Chromium)
After=systemd-user-sessions.service plymouth-quit-wait.service dbus.socket systemd-logind.service getty@tty7.service diaporama-vo.service
Wants=dbus.socket systemd-logind.service diaporama-vo.service
Conflicts=getty@tty7.service
ConditionPathExists=/dev/tty0

[Service]
Type=simple
User=kiosque
PAMName=diaporama-ecran
TTYPath=/dev/tty7
TTYReset=yes
TTYVHangup=yes
TTYVTDisallocate=yes
StandardInput=tty-fail
StandardOutput=journal
StandardError=journal
UtmpIdentifier=tty7
UtmpMode=user
Environment=XDG_SESSION_TYPE=wayland
Environment=XCURSOR_THEME=diaporama-invisible XCURSOR_SIZE=24
ExecStartPre=-+/usr/bin/chvt 7
ExecStart=/usr/bin/cage -d -s -- $PREFIXE/kiosque.sh
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
FIN

# Un bureau (LightDM…) occuperait l'écran : le Pi démarre désormais sans bureau.
BUREAU=""
for dm in lightdm gdm3 sddm; do
	if systemctl is-enabled --quiet "$dm" 2>/dev/null; then
		BUREAU="$dm"
		systemctl disable --quiet "$dm"
	fi
done
systemctl set-default --quiet multi-user.target
systemctl daemon-reload
systemctl enable --quiet diaporama-vo.service diaporama-ecran.service
systemctl enable --now --quiet diaporama-systeme.path
[ -n "$BUREAU" ] && info "Bureau ($BUREAU) désactivé : l'écran est réservé au diaporama."
info "Services : diaporama-vo (appli), diaporama-ecran (affichage), diaporama-systeme (redémarrage depuis l'admin)."

# --- Bascule vers la nouvelle version, avec retour arrière ------------------------------

titre "[5/6] Lancement de la version $VERSION"
ln -sfn "versions/$VERSION" "$PREFIXE/actuelle"
systemctl restart diaporama-vo.service

repond() {
	local i
	for i in $(seq 1 30); do
		curl -fs "$ADRESSE/api/version" 2>/dev/null | grep -q "\"version\":\"$1\"" && return 0
		sleep 1
	done
	return 1
}
if ! repond "$VERSION"; then
	journalctl -u diaporama-vo.service -n 20 --no-pager | sed 's/^/  /' >&2
	if [ -n "$ANCIENNE" ] && [ "$ANCIENNE" != "versions/$VERSION" ]; then
		ln -sfn "$ANCIENNE" "$PREFIXE/actuelle"
		systemctl restart diaporama-vo.service
		echec "la version $VERSION ne démarre pas : retour à ${ANCIENNE#versions/}."
	fi
	echec "l'appli ne démarre pas (journal ci-dessus)."
fi
info "L'appli répond sur le port $PORT."

# On garde la version en place et les deux précédentes.
find "$PREFIXE/versions" -mindepth 1 -maxdepth 1 -type d -printf '%T@ %p\n' | sort -rn | tail -n +4 | cut -d' ' -f2- |
	while read -r ancienne; do
		[ "$ancienne" -ef "$PREFIXE/actuelle" ] || rm -rf -- "$ancienne"
	done

# --- Nom et accès à distance ---------------------------------------------------------------

titre "[6/6] Réseau"
if [ -n "$NOM" ] && [ "$(hostname)" != "$NOM" ]; then
	ANCIEN_NOM=$(hostname)
	hostnamectl set-hostname "$NOM"
	sed -i "s/^127\.0\.1\.1\s.*/127.0.1.1\t$NOM/" /etc/hosts
	grep -q '^127\.0\.1\.1' /etc/hosts || printf '127.0.1.1\t%s\n' "$NOM" >>/etc/hosts
	info "Nom du Pi : $ANCIEN_NOM → $NOM"
fi

# Une erreur NetBird n'empêche pas le diaporama de fonctionner : on prévient et on continue.
netbird_installer() {
	if ! command -v netbird >/dev/null; then
		curl -fsSL https://pkgs.netbird.io/debian/public.key -o /usr/share/keyrings/netbird.asc || return 1
		echo "deb [signed-by=/usr/share/keyrings/netbird.asc] https://pkgs.netbird.io/debian stable main" >/etc/apt/sources.list.d/netbird.list
		apt-get update -qq || return 1
		apt-get install -y -qq netbird >/dev/null || return 1
	fi
	netbird service install >/dev/null 2>&1 || true
	netbird service start >/dev/null 2>&1 || true
	if netbird status 2>/dev/null | grep -q 'Management: Connected'; then
		info "NetBird déjà connecté."
		return 0
	fi
	netbird up --setup-key "$NETBIRD_CLE" ${NETBIRD_URL:+--management-url "$NETBIRD_URL"} >/dev/null || return 1
	info "NetBird connecté."
}
if [ -n "$NETBIRD_CLE" ]; then
	netbird_installer || attention "NetBird n'a pas pu se connecter (clé déjà utilisée ou expirée ?). Le diaporama est installé ; relance la commande avec une nouvelle clé."
fi

# --- Fin ---------------------------------------------------------------------------------

IP=$(hostname -I 2>/dev/null | tr ' ' '\n' | grep -E '^[0-9]+\.' | grep -v '^100\.' | head -n 1 || true)
IP_NETBIRD=$(netbird status 2>/dev/null | awk '/NetBird IP/ { sub(/\/.*/, "", $3); print $3 }' || true)

titre "Installation terminée"
info "Diaporama : http://${IP:-<ip-du-pi>}:$PORT/diaporama (n'importe quel écran du réseau)"
info "Administration : http://${IP:-<ip-du-pi>}:$PORT/admin depuis un ordinateur du réseau."
info "  La première fois, un code s'affiche en bas de l'écran pour choisir le mot de passe."
[ -n "$IP_NETBIRD" ] && info "Par NetBird : http://$IP_NETBIRD:$PORT/admin"
info "Mettre à jour ou réparer : relancer la même commande d'installation."
info "Journal : journalctl -u diaporama-vo -u diaporama-ecran -f"

if [ -n "$BUREAU" ]; then
	if [ "$REDEMARRER" -eq 1 ]; then
		titre "Redémarrage dans 10 secondes pour libérer l'écran (Ctrl+C pour annuler)"
		sleep 10
		systemctl reboot
	else
		attention "redémarre le Pi (sudo reboot) pour que le diaporama prenne l'écran."
	fi
else
	systemctl restart diaporama-ecran.service
	info "Le diaporama s'affiche sur l'écran."
fi
