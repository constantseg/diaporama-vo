// Favori « Envoyer au diaporama ».
// Il tourne dans la page du site ouverte par le vendeur, lit les annonces affichées
// et les envoie à l'appli. Ce fichier est mis sur une seule ligne par le serveur :
// chaque instruction finit par « ; » et les commentaires prennent toute la ligne.
(function () {
  var ADRESSE = '__ADRESSE__';
  var hote = location.hostname;
  // Sites connus ; un autre site est identifié par son domaine (même règle que l'appli).
  var source = /lacentrale\.fr$/.test(hote) ? 'lacentrale'
    : /(zoomcar\.fr|ouestfrance-auto\.com)$/.test(hote) ? 'ouestfrance'
    : /leboncoin\.fr$/.test(hote) ? 'leboncoin'
    : hote.toLowerCase().replace(/^www\./, '');
  var nomSite = { lacentrale: 'La Centrale', ouestfrance: 'Zoomcar', leboncoin: 'Leboncoin' }[source] || source;

  function texte(el) {
    return el ? el.textContent.replace(/\s+/g, ' ').trim() : '';
  }
  function nombre(t) {
    var n = parseInt(String(t || '').replace(/[^\d]/g, ''), 10);
    return isNaN(n) ? 0 : n;
  }
  // Un prix : chiffres groupés par 3 suivis de « € » (« 11 500 € »). Les groupes
  // évitent de coller un nombre voisin (« Peugeot 208 11 500 € »).
  function prix(t) {
    var m = String(t || '').match(/(\d{1,3}(?:[ .\u00a0\u202f]\d{3})*)\s*€/);
    return m ? nombre(m[1]) : nombre(t);
  }
  function carburant(t) {
    var s = t.toLowerCase();
    if (/hybride/.test(s)) return 'Hybride';
    if (/[ée]lectrique/.test(s)) return 'Électrique';
    if (/diesel/.test(s)) return 'Diesel';
    if (/essence/.test(s)) return 'Essence';
    if (/gpl/.test(s)) return 'GPL';
    if (/[ée]thanol/.test(s)) return 'Éthanol';
    return '';
  }
  function trier(car, t) {
    if (/^(19|20)\d\d$/.test(t)) car.annee = parseInt(t, 10);
    else if (/km/i.test(t)) car.km = nombre(t);
    else if (/^manuelle/i.test(t)) car.boite = 'Manuelle';
    else if (/^auto/i.test(t)) car.boite = 'Automatique';
    else if (carburant(t)) car.carburant = carburant(t);
  }
  function absolu(href) {
    try { return new URL(href, location.href).href; } catch (e) { return ''; }
  }

  function laCentrale() {
    var cartes = document.querySelectorAll('[data-testid="vehicleCardV2"]');
    if (!cartes.length) cartes = document.querySelectorAll('a[class*="vehiclecardV2_vehicleCard"]');
    var liste = [];
    for (var i = 0; i < cartes.length; i++) {
      var c = cartes[i];
      var car = {
        titre: texte(c.querySelector('[class*="vehiclecardV2_title"]') || c.querySelector('h3')),
        version: texte(c.querySelector('[class*="vehiclecardV2_subTitle"]')),
        prix: prix(texte(c.querySelector('[class*="vehiclecardV2_vehiclePrice"]')) || texte(c)),
        lien: absolu(c.getAttribute('href') || (c.querySelector('a') || {}).href || ''),
        photos: [], secours: []
      };
      var carac = c.querySelectorAll('[class*="vehiclecardV2_vehicleCharacteristicsItem"]');
      for (var j = 0; j < carac.length; j++) trier(car, texte(carac[j]));
      var vues = {};
      var imgs = c.querySelectorAll('img');
      for (var k = 0; k < imgs.length; k++) {
        var src = imgs[k].currentSrc || imgs[k].src || '';
        var m = src.match(/(W\d+_STANDARD_\d+)/);
        if (!m || vues[m[1]]) continue;
        vues[m[1]] = 1;
        car.photos.push('https://image-annonce.lacentrale.fr/1096x829/' + m[1] + '.jpg');
        car.secours.push(src);
      }
      if (car.titre) liste.push(car);
    }
    return liste;
  }

  // Zoomcar (ex-Ouest-France Auto) depuis 2026 : cartes « product-card ».
  function zoomcar() {
    var cartes = document.querySelectorAll('.product-card');
    var liste = [];
    var vus = {};
    for (var i = 0; i < cartes.length; i++) {
      var c = cartes[i];
      var id = c.getAttribute('data-id');
      var h3 = c.querySelector('.title');
      if (!id || !h3 || vus[id]) continue;
      vus[id] = 1;
      var sous = h3.querySelector('.subtitle');
      var car = {
        version: texte(sous),
        titre: texte(h3).replace(texte(sous), '').trim(),
        prix: prix(texte(c.querySelector('.price'))),
        photos: [], secours: []
      };
      var infos = c.querySelector('.informations');
      var spans = infos ? infos.querySelectorAll('span') : [];
      for (var j = 0; j < spans.length; j++) {
        var icone = (spans[j].querySelector('i') || { className: '' }).className;
        var t = texte(spans[j]);
        if (/calendar/.test(icone)) car.annee = nombre(t);
        else if (/road/.test(icone)) car.km = nombre(t);
        else if (/gas/.test(icone)) car.carburant = carburant(t);
      }
      var img = c.querySelector('img');
      var src = img ? (img.getAttribute('data-original') || img.getAttribute('src') || '') : '';
      if (/^https?:/.test(src)) car.photos.push(src.replace(/_rcrop_\d+-\d+_\./, '.'));
      var ole = c.querySelector('[data-ole-href]');
      try { car.lien = ole ? absolu(atob(ole.getAttribute('data-ole-href'))) : ''; } catch (e) { car.lien = ''; }
      liste.push(car);
    }
    return liste;
  }

  function ouestFrance() {
    if (document.querySelector('.product-card')) return zoomcar();
    var cartes = document.querySelectorAll('.annonce');
    var liste = [];
    var liens = {};
    for (var i = 0; i < cartes.length; i++) {
      var c = cartes[i];
      var a = c.tagName === 'A' ? c : c.querySelector('a[href]');
      var car = {
        titre: texte(c.querySelector('.modele')),
        version: texte(c.querySelector('.version')),
        prix: prix(texte(c.querySelector('.price'))),
        annee: nombre(texte(c.querySelector('.annee'))),
        km: nombre(texte(c.querySelector('.km'))),
        carburant: carburant(texte(c.querySelector('.carburant'))),
        lien: a ? absolu(a.getAttribute('href')) : '',
        photos: [], secours: []
      };
      var imgs = c.querySelectorAll('img[itemprop="image"], img');
      for (var k = 0; k < imgs.length; k++) {
        var src = imgs[k].getAttribute('data-src') || imgs[k].currentSrc || imgs[k].src || '';
        if (/\/annonces\//.test(src) && car.photos.indexOf(src) < 0) car.photos.push(absolu(src));
      }
      if (!car.titre || (car.lien && liens[car.lien])) continue;
      liens[car.lien] = 1;
      liste.push(car);
    }
    return liste;
  }

  // Leboncoin : les annonces sont dans les données de la page (__NEXT_DATA__).
  // On suit les cartes affichées, pour ne prendre que la page en cours, et on
  // complète chaque carte avec ses données (année, km, énergie, boîte, photos).
  function leboncoin() {
    var parId = {};
    var toutes = [];
    function chercher(o, prof) {
      if (!o || typeof o !== 'object' || prof > 14) return;
      if (Array.isArray(o)) {
        for (var i = 0; i < o.length; i++) chercher(o[i], prof + 1);
        return;
      }
      if (o.list_id && o.subject) {
        if (!parId[o.list_id]) { parId[o.list_id] = o; toutes.push(o); }
        return;
      }
      for (var k in o) chercher(o[k], prof + 1);
    }
    var nd = document.getElementById('__NEXT_DATA__');
    if (nd) { try { chercher(JSON.parse(nd.textContent), 0); } catch (e) {} }

    function depuisDonnees(ad) {
      var attr = {};
      var at = ad.attributes || [];
      for (var i = 0; i < at.length; i++) attr[at[i].key] = at[i].value_label || at[i].value;
      var marque = attr.brand || '';
      var modele = attr.model || '';
      var images = ad.images || {};
      var photos = images.urls_large || images.urls || (images.thumb_url ? [images.thumb_url] : []);
      var car = {
        titre: (marque + ' ' + modele).trim() || ad.subject,
        version: marque || modele ? ad.subject : '',
        prix: Array.isArray(ad.price) ? ad.price[0] : nombre(ad.price),
        annee: nombre(attr.regdate),
        km: nombre(attr.mileage),
        carburant: carburant(String(attr.fuel || '')),
        lien: absolu(ad.url || ''),
        photos: photos.slice(0, 6), secours: []
      };
      var boite = String(attr.gearbox || '');
      if (/^manuelle/i.test(boite)) car.boite = 'Manuelle';
      else if (/^auto/i.test(boite)) car.boite = 'Automatique';
      return car;
    }

    var liste = [];
    var liens = {};
    var cartes = document.querySelectorAll('[data-qa-id="aditem_container"]');
    for (var i = 0; i < cartes.length; i++) {
      var c = cartes[i];
      var a = c.tagName === 'A' ? c : c.querySelector('a[href]');
      var href = a ? (a.getAttribute('href') || '') : '';
      var m = href.match(/(\d{6,})/);
      var car;
      if (m && parId[m[1]]) {
        car = depuisDonnees(parId[m[1]]);
      } else {
        car = { titre: texte(c.querySelector('[data-qa-id="aditem_title"]')), prix: 0, lien: absolu(href), photos: [], secours: [] };
        var elements = c.querySelectorAll('p, span');
        for (var e = 0; e < elements.length; e++) {
          var t = texte(elements[e]);
          if (!car.prix && /^\d[\d .\u00a0\u202f]*€$/.test(t)) car.prix = nombre(t);
          if (/·|•/.test(t) && t.length < 120) {
            var morceaux = t.split(/·|•/);
            for (var j = 0; j < morceaux.length; j++) trier(car, morceaux[j].trim());
          }
        }
        if (!car.prix) car.prix = prix(texte(c));
        var img = c.querySelector('img');
        if (img && /^https?:/.test(img.getAttribute('src') || '')) car.photos.push(img.getAttribute('src'));
      }
      if (!car.titre || (car.lien && liens[car.lien])) continue;
      liens[car.lien] = 1;
      liste.push(car);
    }
    if (!liste.length) for (var n = 0; n < toutes.length; n++) liste.push(depuisDonnees(toutes[n]));
    return liste;
  }

  // Autres sites : beaucoup publient leurs annonces en données standard
  // (schema.org, balises « application/ld+json ») pour les moteurs de recherche.
  function generique() {
    var liste = [];
    var vus = {};
    function ajouter(o) {
      var offre = o.offers ? (Array.isArray(o.offers) ? o.offers[0] : o.offers) : {};
      var p = nombre((offre && offre.price) || o.price);
      var nom = String(o.name || '');
      if (!nom || !p) return;
      var lien = absolu(o.url || (offre && offre.url) || '');
      var cle = lien || nom + p;
      if (vus[cle]) return;
      vus[cle] = 1;
      var images = o.image ? (Array.isArray(o.image) ? o.image : [o.image]) : [];
      var photos = [];
      for (var i = 0; i < images.length && photos.length < 6; i++) {
        var u = typeof images[i] === 'string' ? images[i] : images[i] && (images[i].url || images[i].contentUrl);
        if (u) photos.push(absolu(u));
      }
      var km = o.mileageFromOdometer;
      var car = {
        titre: nom,
        version: String(o.vehicleConfiguration || ''),
        prix: p,
        annee: nombre(String(o.vehicleModelDate || o.dateVehicleFirstRegistered || o.productionDate || '').slice(0, 4)),
        km: nombre(km && typeof km === 'object' ? km.value : km),
        carburant: carburant(String(o.fuelType || (o.vehicleEngine && o.vehicleEngine.fuelType) || '')),
        lien: lien,
        photos: photos, secours: []
      };
      var boite = String(o.vehicleTransmission || '');
      if (/manu/i.test(boite)) car.boite = 'Manuelle';
      else if (/auto/i.test(boite)) car.boite = 'Automatique';
      liste.push(car);
    }
    function chercher(o, prof) {
      if (!o || typeof o !== 'object' || prof > 10) return;
      if (Array.isArray(o)) {
        for (var i = 0; i < o.length; i++) chercher(o[i], prof + 1);
        return;
      }
      if (o.name && (o.offers || o.price)) ajouter(o);
      for (var k in o) if (k !== 'offers') chercher(o[k], prof + 1);
    }
    var scripts = document.querySelectorAll('script[type="application/ld+json"]');
    for (var i = 0; i < scripts.length; i++) {
      try { chercher(JSON.parse(scripts[i].textContent), 0); } catch (e) {}
    }
    return liste;
  }

  var vehicules = source === 'lacentrale' ? laCentrale()
    : source === 'ouestfrance' ? ouestFrance()
    : source === 'leboncoin' ? leboncoin()
    : [];
  if (!vehicules.length) vehicules = generique();
  if (!vehicules.length) {
    alert('Aucun véhicule trouvé sur cette page (' + nomSite + ').\nOuvrez la page des annonces du garage (la liste des véhicules), attendez qu\'elle soit chargée, puis recliquez sur le bouton.\nSi ça ne marche toujours pas, ce site n\'est pas encore reconnu : enregistrez la page (Ctrl + S) et envoyez-la pour qu\'il soit ajouté.');
    return;
  }

  // La fenêtre s'ouvre tout de suite, pendant le clic : sinon le navigateur la bloque.
  var fenetre = window.open('', 'diaporama-import');

  function envoyer() {
    for (var i = 0; i < vehicules.length; i++) delete vehicules[i].secours;
    var donnees = encodeURIComponent(JSON.stringify({ source: source, nomSite: nomSite, page: location.href, vehicules: vehicules }));
    var url = ADRESSE + '/importer#' + donnees;
    if (fenetre) fenetre.location.href = url;
    else location.href = url;
  }

  // Les photos en grand format de La Centrale existent-elles toujours ?
  // Sinon, on garde celles de la page, plus petites.
  var essai = vehicules[0].photos[0];
  if (source !== 'lacentrale' || !essai) return envoyer();
  var img = new Image();
  var fini = false;
  function suite(ok) {
    if (fini) return;
    fini = true;
    if (!ok) for (var i = 0; i < vehicules.length; i++) vehicules[i].photos = vehicules[i].secours;
    envoyer();
  }
  img.onload = function () { suite(img.naturalWidth > 400); };
  img.onerror = function () { suite(false); };
  setTimeout(function () { suite(false); }, 5000);
  img.src = essai;
})();
