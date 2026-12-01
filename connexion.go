package main

// Mot de passe de l'administration et sessions.
//
// Depuis la machine elle-même (127.0.0.1), l'administration s'ouvre sans mot de passe.
// Depuis le réseau, il faut un mot de passe. Pour le choisir la première fois, ou le
// remplacer s'il est oublié, un code à 6 chiffres s'affiche sur l'écran branché à la
// machine : il prouve qu'on est devant l'écran. Les données sont dans acces.json, à part
// d'etat.json pour ne jamais partir dans une sauvegarde.

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"sync"
	"time"
)

const (
	nomCookie         = "diaporama_session"
	dureeSession      = 30 * 24 * time.Hour
	iterationsPBKDF2  = 100_000 // < 1 s sur un Raspberry Pi 3, qui n'a pas d'instructions SHA-256
	longueurMinMdp    = 4
	dureeCodeOubli    = 15 * time.Minute
	essaisCodeMax     = 5
	fenetreEssais     = 5 * time.Minute
	essaisParIPMax    = 5
	essaisGlobauxMax  = 30
	intervalleCodeMin = 30 * time.Second
)

var (
	errTropDEssais  = errors.New("trop d'essais : réessayez dans quelques minutes")
	errMdpTropCourt = fmt.Errorf("le mot de passe doit faire au moins %d caractères", longueurMinMdp)
	errCodeFaux     = errors.New("code incorrect")
)

type hachage struct {
	Sel        string `json:"sel"`
	Valeur     string `json:"valeur"`
	Iterations int    `json:"iterations"`
}

type session struct {
	Jeton  string    `json:"jeton"` // empreinte SHA-256 du jeton du cookie, jamais le jeton lui-même
	Expire time.Time `json:"expire"`
}

type donneesAcces struct {
	MotDePasse *hachage  `json:"motDePasse,omitempty"`
	Sessions   []session `json:"sessions"`
}

// Acces garde le mot de passe, les sessions et le code affiché à l'écran.
type Acces struct {
	mu       sync.Mutex
	chemin   string
	d        donneesAcces
	horloge  func() time.Time
	code     string
	codeFin  time.Time // zéro : pas d'expiration (première configuration)
	codeRate int
	dernier  time.Time // dernière demande de code
	echecs   map[string][]time.Time
}

func OuvrirAcces(chemin string) (*Acces, error) {
	a := &Acces{chemin: chemin, horloge: time.Now, echecs: map[string][]time.Time{}}
	data, err := os.ReadFile(chemin)
	if errors.Is(err, os.ErrNotExist) {
		return a, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &a.d); err != nil {
		return nil, fmt.Errorf("%s illisible : %w", chemin, err)
	}
	return a, nil
}

func (a *Acces) enregistrer() error {
	maintenant := a.horloge()
	gardees := a.d.Sessions[:0]
	for _, s := range a.d.Sessions {
		if s.Expire.After(maintenant) {
			gardees = append(gardees, s)
		}
	}
	a.d.Sessions = gardees
	data, err := json.MarshalIndent(a.d, "", "  ")
	if err != nil {
		return err
	}
	tmp := a.chemin + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, a.chemin)
}

func hacher(mdp string, sel []byte, iterations int) string {
	cle, _ := pbkdf2.Key(sha256.New, mdp, sel, iterations, 32)
	return hex.EncodeToString(cle)
}

func empreinte(jeton string) string {
	e := sha256.Sum256([]byte(jeton))
	return hex.EncodeToString(e[:])
}

func aleatoire(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Defini : un mot de passe existe.
func (a *Acces) Defini() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.d.MotDePasse != nil
}

// limite refuse quand cette adresse, ou tout le monde, s'est trompé trop souvent récemment.
func (a *Acces) limite(ip string) bool {
	maintenant := a.horloge()
	total := 0
	for cle, liste := range a.echecs {
		recents := liste[:0]
		for _, t := range liste {
			if maintenant.Sub(t) < fenetreEssais {
				recents = append(recents, t)
			}
		}
		if len(recents) == 0 {
			delete(a.echecs, cle)
			continue
		}
		a.echecs[cle] = recents
		total += len(recents)
	}
	return len(a.echecs[ip]) >= essaisParIPMax || total >= essaisGlobauxMax
}

func (a *Acces) echec(ip string) { a.echecs[ip] = append(a.echecs[ip], a.horloge()) }

// Connecter vérifie le mot de passe et ouvre une session ; renvoie le jeton du cookie.
func (a *Acces) Connecter(ip, mdp string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.limite(ip) {
		return "", errTropDEssais
	}
	h := a.d.MotDePasse
	if h == nil {
		return "", errors.New("aucun mot de passe n'est encore choisi")
	}
	sel, _ := hex.DecodeString(h.Sel)
	if subtle.ConstantTimeCompare([]byte(hacher(mdp, sel, h.Iterations)), []byte(h.Valeur)) != 1 {
		a.echec(ip)
		return "", errors.New("mot de passe incorrect")
	}
	return a.nouvelleSession()
}

func (a *Acces) nouvelleSession() (string, error) {
	jeton := aleatoire(32)
	a.d.Sessions = append(a.d.Sessions, session{Jeton: empreinte(jeton), Expire: a.horloge().Add(dureeSession)})
	return jeton, a.enregistrer()
}

// SessionValide : le jeton du cookie correspond à une session en cours.
func (a *Acces) SessionValide(jeton string) bool {
	if jeton == "" {
		return false
	}
	e := empreinte(jeton)
	a.mu.Lock()
	defer a.mu.Unlock()
	maintenant := a.horloge()
	for _, s := range a.d.Sessions {
		if subtle.ConstantTimeCompare([]byte(s.Jeton), []byte(e)) == 1 && s.Expire.After(maintenant) {
			return true
		}
	}
	return false
}

func (a *Acces) Deconnecter(jeton string) {
	e := empreinte(jeton)
	a.mu.Lock()
	defer a.mu.Unlock()
	for i, s := range a.d.Sessions {
		if s.Jeton == e {
			a.d.Sessions = append(a.d.Sessions[:i], a.d.Sessions[i+1:]...)
			a.enregistrer()
			return
		}
	}
}

// ChangerMotDePasse remplace le mot de passe et ferme toutes les sessions ;
// renvoie une nouvelle session pour la personne qui vient de le choisir.
func (a *Acces) ChangerMotDePasse(mdp string) (string, error) {
	if len([]rune(mdp)) < longueurMinMdp {
		return "", errMdpTropCourt
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.changer(mdp)
}

func (a *Acces) changer(mdp string) (string, error) {
	sel := make([]byte, 16)
	rand.Read(sel)
	a.d.MotDePasse = &hachage{Sel: hex.EncodeToString(sel), Valeur: hacher(mdp, sel, iterationsPBKDF2), Iterations: iterationsPBKDF2}
	a.d.Sessions = nil
	a.code, a.codeFin, a.codeRate = "", time.Time{}, 0
	return a.nouvelleSession()
}

// CodeEcran : le code à afficher sur l'écran de la machine, ou "" s'il n'y en a pas.
// Sans mot de passe, un code existe toujours (première configuration).
func (a *Acces) CodeEcran() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.d.MotDePasse == nil {
		if a.code == "" {
			a.code, a.codeFin = nouveauCode(), time.Time{}
		}
		return a.code
	}
	if a.code != "" && a.horloge().Before(a.codeFin) {
		return a.code
	}
	return ""
}

func nouveauCode() string {
	n, _ := rand.Int(rand.Reader, big.NewInt(1_000_000))
	return fmt.Sprintf("%06d", n.Int64())
}

// DemanderCode : mot de passe oublié, un nouveau code s'affiche sur l'écran pendant 15 minutes.
func (a *Acces) DemanderCode() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	maintenant := a.horloge()
	if maintenant.Sub(a.dernier) < intervalleCodeMin {
		return errors.New("un code vient d'être affiché : regardez l'écran, ou réessayez dans une minute")
	}
	a.dernier = maintenant
	a.code, a.codeFin, a.codeRate = nouveauCode(), maintenant.Add(dureeCodeOubli), 0
	return nil
}

// DefinirAvecCode choisit le mot de passe grâce au code affiché à l'écran.
func (a *Acces) DefinirAvecCode(ip, code, mdp string) (string, error) {
	if len([]rune(mdp)) < longueurMinMdp {
		return "", errMdpTropCourt
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.limite(ip) {
		return "", errTropDEssais
	}
	valide := a.code != "" && (a.codeFin.IsZero() || a.horloge().Before(a.codeFin))
	if !valide || subtle.ConstantTimeCompare([]byte(code), []byte(a.code)) != 1 {
		a.echec(ip)
		if valide {
			a.codeRate++
			if a.codeRate >= essaisCodeMax {
				a.code = "" // trop d'erreurs : un nouveau code sera affiché
			}
		}
		return "", errCodeFaux
	}
	return a.changer(mdp)
}
