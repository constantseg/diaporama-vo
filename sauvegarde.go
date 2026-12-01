package main

// Sauvegarde et restauration : un .zip avec etat.json (réglages, véhicules, publicités)
// et le dossier medias (logo, images et vidéos des publicités). Le mot de passe
// (acces.json) n'en fait pas partie.

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const tailleMaxSauvegarde = 2 << 30 // 2 Go : les vidéos des publicités peuvent être lourdes

func (a *Appli) apiSauvegarde(w http.ResponseWriter, r *http.Request) {
	var etat []byte
	a.stock.Lire(func(e *Etat) { etat, _ = json.MarshalIndent(e, "", "  ") })

	nom := fmt.Sprintf("diaporama-vo-%s.zip", time.Now().Format("2006-01-02"))
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+nom+`"`)
	w.Header().Set("Cache-Control", "no-store")
	z := zip.NewWriter(w)
	defer z.Close()

	f, err := z.CreateHeader(&zip.FileHeader{Name: "etat.json", Method: zip.Deflate, Modified: time.Now()})
	if err != nil {
		return
	}
	f.Write(etat)

	fichiers, _ := os.ReadDir(a.medias)
	for _, fi := range fichiers {
		if !fi.Type().IsRegular() || strings.HasPrefix(fi.Name(), ".") {
			continue
		}
		info, err := fi.Info()
		if err != nil {
			continue
		}
		src, err := os.Open(filepath.Join(a.medias, fi.Name()))
		if err != nil {
			continue
		}
		// Images et vidéos sont déjà compressées : on les range telles quelles.
		dst, err := z.CreateHeader(&zip.FileHeader{Name: "medias/" + fi.Name(), Method: zip.Store, Modified: info.ModTime()})
		if err == nil {
			io.Copy(dst, src)
		}
		src.Close()
	}
}

type resultatRestauration struct {
	Vehicules int `json:"vehicules"`
	Pubs      int `json:"pubs"`
	Medias    int `json:"medias"`
}

func (a *Appli) apiRestauration(w http.ResponseWriter, r *http.Request) {
	// Le fichier est écrit dans le dossier des données, pas en mémoire : sur un Raspberry Pi,
	// /tmp est souvent en mémoire vive et une sauvegarde avec des vidéos ne tiendrait pas.
	tmp, err := os.CreateTemp(a.dossier, ".restauration-*.zip")
	if err != nil {
		erreur(w, 500, err.Error())
		return
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if _, err := io.Copy(tmp, http.MaxBytesReader(w, r.Body, tailleMaxSauvegarde)); err != nil {
		erreur(w, 400, "fichier trop gros ou envoi interrompu")
		return
	}
	res, err := a.restaurer(tmp.Name())
	if err != nil {
		erreur(w, 400, err.Error())
		return
	}
	log.Printf("restauration : %d véhicules, %d publicités, %d médias", res.Vehicules, res.Pubs, res.Medias)
	envoyerJSON(w, res)
}

// restaurer remplace l'état par celui de la sauvegarde. Accepte aussi le dossier « donnees »
// d'une ancienne installation, zippé tel quel (etat.json et medias/ dans un sous-dossier).
func (a *Appli) restaurer(chemin string) (resultatRestauration, error) {
	var res resultatRestauration
	z, err := zip.OpenReader(chemin)
	if err != nil {
		return res, errors.New("ce fichier n'est pas un .zip de sauvegarde")
	}
	defer z.Close()

	// etat.json le moins profond donne le dossier de départ de la sauvegarde.
	var etatZip *zip.File
	for _, f := range z.File {
		nom := strings.ReplaceAll(f.Name, `\`, "/")
		if path.Base(nom) != "etat.json" {
			continue
		}
		if etatZip == nil || strings.Count(nom, "/") < strings.Count(strings.ReplaceAll(etatZip.Name, `\`, "/"), "/") {
			etatZip = f
		}
	}
	if etatZip == nil {
		return res, errors.New("pas de etat.json dans ce .zip : ce n'est pas une sauvegarde du diaporama")
	}
	racine := path.Dir(strings.ReplaceAll(etatZip.Name, `\`, "/"))
	if racine == "." {
		racine = ""
	} else {
		racine += "/"
	}

	src, err := etatZip.Open()
	if err != nil {
		return res, err
	}
	data, err := io.ReadAll(io.LimitReader(src, 50<<20))
	src.Close()
	if err != nil {
		return res, err
	}
	var brut struct {
		Reglages *json.RawMessage `json:"reglages"`
	}
	var nouvel Etat
	if json.Unmarshal(data, &brut) != nil || brut.Reglages == nil || json.Unmarshal(data, &nouvel) != nil {
		return res, errors.New("etat.json illisible dans cette sauvegarde")
	}
	nouvel.Reglages.migrer()
	if nouvel.Reglages.NomGarage == "" {
		nouvel.Reglages.NomGarage = reglagesParDefaut().NomGarage
	}
	if nouvel.Reglages.DureeVehicule == 0 {
		nouvel.Reglages.DureeVehicule = 10
	}
	if nouvel.Reglages.PubTousLes == 0 {
		nouvel.Reglages.PubTousLes = 3
	}
	nouvel.Reglages.DureeVehicule = min(max(nouvel.Reglages.DureeVehicule, 3), 120)
	nouvel.Reglages.PubTousLes = min(max(nouvel.Reglages.PubTousLes, 1), 50)
	nouvel.Reglages.Sites = nettoyerSites(nouvel.Reglages.Sites)
	nouvel.Reglages.Animations, nouvel.Reglages.Resolution = reglageAnimations(nouvel.Reglages.Animations), reglageResolution(nouvel.Reglages.Resolution)

	// Médias : seulement des fichiers posés directement dans medias/, sous leur seul nom.
	for _, f := range z.File {
		nom := strings.ReplaceAll(f.Name, `\`, "/")
		if !strings.HasPrefix(nom, racine+"medias/") || f.FileInfo().IsDir() {
			continue
		}
		base := strings.TrimPrefix(nom, racine+"medias/")
		if base == "" || strings.Contains(base, "/") || strings.HasPrefix(base, ".") || base != filepath.Base(base) {
			continue
		}
		if f.UncompressedSize64 > tailleMaxMedia {
			return res, fmt.Errorf("%s dépasse %d Mo", base, tailleMaxMedia>>20)
		}
		if err := extraire(f, filepath.Join(a.medias, base)); err != nil {
			return res, fmt.Errorf("%s : %w", base, err)
		}
		res.Medias++
	}

	// L'état en place est gardé à côté, au cas où.
	if ancien, err := os.ReadFile(a.stock.chemin); err == nil {
		os.WriteFile(filepath.Join(a.dossier, "etat.avant-restauration.json"), ancien, 0o644)
	}
	err = a.stock.Modifier(func(e *Etat) error {
		*e = nouvel
		return nil
	})
	res.Vehicules, res.Pubs = len(nouvel.Vehicules), len(nouvel.Pubs)
	return res, err
}

func extraire(f *zip.File, dest string) error {
	src, err := f.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	tmp := dest + ".tmp"
	dst, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, io.LimitReader(src, tailleMaxMedia+1))
	if e := dst.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dest)
}
