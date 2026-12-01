package main

import (
	"net"
	"net/http"
)

func ipDe(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

func poserCookie(w http.ResponseWriter, jeton string) {
	http.SetCookie(w, &http.Cookie{
		Name: nomCookie, Value: jeton, Path: "/",
		MaxAge: int(dureeSession.Seconds()), HttpOnly: true, SameSite: http.SameSiteLaxMode,
	})
}

// apiConnexionEtat : la page de connexion demande s'il faut se connecter ou choisir le mot de passe.
func (a *Appli) apiConnexionEtat(w http.ResponseWriter, r *http.Request) {
	envoyerJSON(w, map[string]bool{
		"defini":   a.acces.Defini(),
		"connecte": local(r) || a.sessionOuverte(r),
		"local":    local(r),
	})
}

func (a *Appli) apiConnexion(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MotDePasse string `json:"motDePasse"`
	}
	if err := lireJSON(r, &req); err != nil {
		erreur(w, 400, err.Error())
		return
	}
	jeton, err := a.acces.Connecter(ipDe(r), req.MotDePasse)
	if err != nil {
		code := http.StatusUnauthorized
		if err == errTropDEssais {
			code = http.StatusTooManyRequests
		}
		erreur(w, code, err.Error())
		return
	}
	poserCookie(w, jeton)
	envoyerJSON(w, map[string]bool{"ok": true})
}

func (a *Appli) apiDeconnexion(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(nomCookie); err == nil {
		a.acces.Deconnecter(c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: nomCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	envoyerJSON(w, map[string]bool{"ok": true})
}

// apiDemanderCode : « mot de passe oublié », un code s'affiche sur l'écran de la machine.
func (a *Appli) apiDemanderCode(w http.ResponseWriter, r *http.Request) {
	if err := a.acces.DemanderCode(); err != nil {
		erreur(w, http.StatusTooManyRequests, err.Error())
		return
	}
	envoyerJSON(w, map[string]bool{"ok": true})
}

// apiPremiere : choisir le mot de passe (première fois ou après un oubli) avec le code de l'écran.
func (a *Appli) apiPremiere(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code       string `json:"code"`
		MotDePasse string `json:"motDePasse"`
	}
	if err := lireJSON(r, &req); err != nil {
		erreur(w, 400, err.Error())
		return
	}
	jeton, err := a.acces.DefinirAvecCode(ipDe(r), req.Code, req.MotDePasse)
	if err != nil {
		code := http.StatusBadRequest
		switch err {
		case errTropDEssais:
			code = http.StatusTooManyRequests
		case errCodeFaux:
			code = http.StatusUnauthorized
		}
		erreur(w, code, err.Error())
		return
	}
	poserCookie(w, jeton)
	envoyerJSON(w, map[string]bool{"ok": true})
}

// apiMotDePasse : changer le mot de passe depuis l'administration (déjà connecté).
func (a *Appli) apiMotDePasse(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MotDePasse string `json:"motDePasse"`
	}
	if err := lireJSON(r, &req); err != nil {
		erreur(w, 400, err.Error())
		return
	}
	jeton, err := a.acces.ChangerMotDePasse(req.MotDePasse)
	if err != nil {
		erreur(w, 400, err.Error())
		return
	}
	// Les autres sessions sont fermées ; celle-ci reste ouverte.
	if !local(r) {
		poserCookie(w, jeton)
	}
	envoyerJSON(w, map[string]bool{"ok": true})
}
