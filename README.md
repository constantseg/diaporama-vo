# Diaporama VO

Affiche les véhicules d'occasion d'un garage et ses publicités sur un écran en vitrine ou en salle d'exposition.
Remplace d'anciens scripts Python (Selenium, pages La Centrale enregistrées à la main, Apache).

- Un seul exécutable (Go, bibliothèque standard uniquement) qui sert les pages sur le port 8642. L'administration ne répond qu'au PC lui-même (`acces.go`) ; les autres appareils du réseau n'ont que le diaporama (`http://<ip>:8642/diaporama`). Option `-local` pour tout réserver au PC.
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

## En préparation

Une version pour Raspberry Pi : le boîtier héberge l'appli et affiche le diaporama en kiosque,
l'administration s'ouvre depuis le réseau avec un mot de passe, et les mises à jour arrivent par les versions publiées ici.

## Droits

© 2026 Constant Segretain. Tous droits réservés. Le code est public pour être consulté ;
il n'est pas proposé sous licence libre.
