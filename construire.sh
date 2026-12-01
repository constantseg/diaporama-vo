#!/bin/sh
# Construit les paquets : dist/DiaporamaVO.zip (Windows) et dist/DiaporamaVO-linux.tar.gz (tests)
# Usage : ./construire.sh [fichier de réglages, garage.conf par défaut]
# Le fichier de réglages (voir garage.conf.exemple) donne le nom, le logo et les adresses
# des annonces du garage. Il n'est pas publié. Sans lui, les paquets partent vierges.
set -e
cd "$(dirname "$0")"
CONF="${1:-garage.conf}"
go vet ./...
go test ./...

rm -rf dist && mkdir -p dist/DiaporamaVO/donnees/medias dist/DiaporamaVO-linux
# -H=windowsgui : pas de fenêtre noire ouverte en permanence.
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H=windowsgui -s -w" -o "dist/DiaporamaVO/Diaporama VO.exe" .
cp Lisez-moi.txt dist/DiaporamaVO/

# Réglages de départ du garage, s'ils sont fournis.
if [ -f "$CONF" ]; then
  NOM_GARAGE="" LOGO="" LIEN_LACENTRALE="" LIEN_ZOOMCAR="" LIEN_LEBONCOIN=""
  . "$(cd "$(dirname "$CONF")" && pwd)/$(basename "$CONF")"
  json() { printf '%s' "$1" | sed 's/\\/\\\\/g; s/"/\\"/g'; }
  LOGO_JSON=""
  if [ -n "$LOGO" ]; then
    cp "$LOGO" dist/DiaporamaVO/donnees/medias/logo.png
    LOGO_JSON='"logo":"logo.png",'
  fi
  printf '{"reglages":{"nomGarage":"%s",%s"dureeVehicule":10,"pubTousLes":3,"sites":[{"id":"lacentrale","nom":"La Centrale","lien":"%s"},{"id":"ouestfrance","nom":"Zoomcar","lien":"%s"},{"id":"leboncoin","nom":"Leboncoin","lien":"%s"}]}}\n' \
    "$(json "${NOM_GARAGE:-Véhicules d'occasion}")" "$LOGO_JSON" \
    "$(json "$LIEN_LACENTRALE")" "$(json "$LIEN_ZOOMCAR")" "$(json "$LIEN_LEBONCOIN")" \
    > dist/DiaporamaVO/donnees/etat.json
  echo "Réglages de départ : $CONF"
else
  echo "Pas de $CONF : paquets sans réglages de départ."
fi

# Version Linux, pour les tests : mêmes données de départ.
GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/DiaporamaVO-linux/diaporama-vo .
cp -r dist/DiaporamaVO/donnees dist/DiaporamaVO-linux/
cat > dist/DiaporamaVO-linux/lancer.sh <<'FIN'
#!/bin/sh
# Lance l'appli. Administration : http://127.0.0.1:8642/admin (sur ce PC seulement).
# Diaporama depuis un autre appareil du réseau : http://<ip-de-ce-pc>:8642/diaporama
cd "$(dirname "$0")" && exec ./diaporama-vo "$@"
FIN
chmod +x dist/DiaporamaVO-linux/lancer.sh dist/DiaporamaVO-linux/diaporama-vo

(cd dist && zip -qr DiaporamaVO.zip DiaporamaVO && tar czf DiaporamaVO-linux.tar.gz DiaporamaVO-linux)
ls -l dist/DiaporamaVO.zip dist/DiaporamaVO-linux.tar.gz
