# Diaporama VO

Affiche les véhicules d'occasion d'un garage et ses publicités sur un écran en vitrine ou en salle d'exposition.
Remplace d'anciens scripts Python (Selenium, pages La Centrale enregistrées à la main, Apache).

- Un seul exécutable (Go, bibliothèque standard uniquement) qui sert les pages sur le port 8642, sur tout le réseau local. Le diaporama est ouvert à tous les écrans (`http://<ip>:8642/diaporama`). L'administration s'ouvre sans mot de passe sur la machine elle-même, avec un mot de passe depuis le réseau (`acces.go`, `connexion.go`). Option `-local` pour tout réserver à la machine.
- Mot de passe : haché en PBKDF2-SHA256 dans `acces.json`, session par cookie `HttpOnly` `SameSite=Lax` de 30 jours, essais limités, envois d'un autre site refusés. Pour le choisir la première fois ou après un oubli, un code à 6 chiffres s'affiche sur l'écran branché à la machine (et seulement sur lui).
- Sauvegarde et restauration en `.zip` (`sauvegarde.go`) : `etat.json` et les médias, sans le mot de passe.
- Écrans : chaque diaporama signale sa définition, son rendu graphique et sa fluidité (images par seconde pendant les fondus), visibles dans Réglages (`ecrans.go`).
- `/admin` : mise à jour des annonces, liste des véhicules (masquer, ordre), publicités (image ou vidéo MP4), réglages.
- `/diaporama` : la page à mettre en plein écran.
- Les annonces arrivent par le favori « Envoyer au diaporama » (`web/favori.js`), cliqué par le
  vendeur sur la page du garage dans son propre navigateur : les sites d'annonces bloquent les robots
  (DataDome pour La Centrale, Imperva pour Zoomcar) et l'appli ne contourne pas ces protections.
  Le favori reconnaît La Centrale, Zoomcar et Leboncoin, et lit les données schema.org des autres sites.
- Un véhicule présent sur plusieurs sites est fusionné (même année, même prix, km proche).
  Un véhicule absent du dernier import de son site est considéré comme vendu.

## Construire

```sh
cp garage.conf.exemple garage.conf   # nom, logo et adresses des annonces du garage (facultatif)
./construire.sh
```

Résultat : `dist/DiaporamaVO.zip` (Windows) et `dist/DiaporamaVO-linux.tar.gz` (tests : `./lancer.sh`, puis `http://127.0.0.1:8642/admin`).
Les tests (`go test ./...`) utilisent des extraits de pages anonymisés, dans `testdata/`.
Mode d'emploi pour l'utilisateur : `Lisez-moi.txt`.

## Raspberry Pi

Sur un Raspberry Pi 3, 4 ou 5 avec Raspberry Pi OS (64 bits conseillé), Lite ou bureau :

```sh
curl -fsSL https://github.com/constantseg/diaporama-vo/releases/latest/download/installer.sh | sudo bash
```

L'installateur (`deploiement/installer.sh`) :
- télécharge la version publiée pour l'architecture du Pi et vérifie son empreinte SHA-256 ;
- installe l'appli comme service (`diaporama-vo`, compte sans droits, données dans `/var/lib/diaporama-vo`) ;
- affiche le diaporama en plein écran au démarrage (`diaporama-ecran` : cage + Chromium, relancé s'il s'arrête) ;
- revient à la version précédente si la nouvelle ne démarre pas, et garde les deux dernières ;
- permet de mettre à jour, redémarrer le Pi ou relancer l'affichage depuis l'administration :
  l'appli, sans droits, dépose une demande dans `/run/diaporama-vo`, que le service root
  `diaporama-systeme` exécute s'il fait partie de sa liste fermée (`systeme.go`, `miseajour.go`).
  La mise à jour lance l'installateur de la dernière version, après vérification de son empreinte.

Options : `--netbird CLE` (accès à distance), `--nom NOM`, `--version V`, `--essai` (vérifie sans rien installer), `--aide`.
Relancer la commande met à jour ou répare l'installation, sans toucher aux données.

Administration : `http://ip-du-pi:8642/admin` depuis un ordinateur du réseau. La première fois,
un code s'affiche en bas de l'écran du Pi pour choisir le mot de passe.
Définition de l'écran : celle de l'écran, 1920 × 1080 au plus (1280 × 720 au choix, plus fluide mais moins net). Animations automatiques : zoom lent et fondus longs
si l'écran dessine avec sa carte graphique et tient 40 images/s pendant les fondus, légères sinon.
Les deux se règlent dans Réglages.

Publier une version : `git tag v2026.12.01-1 && git push origin v2026.12.01-1`
(GitHub Actions teste, compile et publie, voir `.github/workflows/version.yml`).

## Droits

© 2026 Constant Segretain. Tous droits réservés. Le code est public pour être consulté ;
il n'est pas proposé sous licence libre.
