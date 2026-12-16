# Modèle de sécurité

## Actifs protégés

- intégrité de la blockchain et des données du store ;
- secrets RPC Bitcoin ;
- ressources CPU, disque et température du boîtier ;
- réseau local de l’opérateur ;
- confiance dans le catalogue communautaire.

Le MVP ne gère ni seed ni clé privée et lance Bitcoin Core avec
`-disablewallet=1`.

## Frontières

- le port web 8080 et le P2P Bitcoin 8333 sont publiés. Le port 8788 des
  réglages LCD est réservé à la boucle locale IPv4 ;
- le RPC 8332 reste sur le réseau Docker privé ;
- l’API web ne monte jamais le Docker socket ;
- le conteneur web perd toutes ses capabilities ; les entrypoints de Bitcoin,
  du mineur et de l’API ne reçoivent que les capacités nécessaires pour
  préparer leurs volumes, puis `gosu` abandonne l’identité root et ces
  capacités avant de démarrer le processus applicatif ;
- Bitcoin reçoit en plus `CAP_DAC_READ_SEARCH` pendant cette préparation afin
  de reprendre un ancien datadir root en mode `0700`. `bitcoind` s’exécute
  ensuite sous l’UID dédié `10001`, sans cette capacité ;
- le mineur est un profil Compose séparé, sans privilège et opt-in ;
- l’agent Go lit `/api/screen` et tourne sous `MemoryMax=48M` sans accès disque
  en écriture. Son jeton autorise uniquement `GET` et `PATCH` sur
  `/api/settings` par le proxy local. Le proxy Web efface les en-têtes
  réservés à l’écran ;
- le lien avatar de l’agent Go ([protocole](AVATAR_LINK.md)) est désactivé par
  défaut : sans `avatarLink` dans `screen.json`, aucun port n’est ouvert. Activé,
  il n’écoute qu’une adresse IP explicite d’un **réseau privé** (bouclage, RFC 1918,
  IPv6 unique-local, lien local ou `100.64.0.0/10` des VPN type Tailscale) : un
  joker, une adresse publique, un hôte vide ou un nom d’hôte est refusé au
  démarrage. Il sert au plus 16 connexions simultanées (au-delà, elles attendent
  dans la file du noyau) et garde les délais du serveur. Il exige une signature
  HMAC-SHA256 avec horodatage sur chaque requête, **refuse un couple
  (horodatage, signature) déjà vu** dans la fenêtre de ±30 s (`401`, mémoire
  bornée à 1024 couples, purgée au-delà de la fenêtre) avant de décompter la
  limite de débit, de sorte qu’un message capturé ne peut pas vider ce quota. Il
  ne transporte que trois énumérations (état, humeur, pose de bouche), jamais de
  contenu. Il ne doit jamais être redirigé vers Internet ; le secret et les
  signatures ne sont jamais journalisés ;
- le réseau Docker `nodi-private` n’est pas `internal` : le conteneur API peut
  joindre Internet. Il ne le fait que pour le [catalogue d’avatars](#catalogue-davatars),
  sur action manuelle, jamais pour Bitcoin ni le mineur (qui n’ont aucune
  nouvelle exposition) ;
- chaque service a une limite mémoire, un plafond de processus
  (`pids_limit`) et des journaux plafonnés (10 Mo × 3) pour qu’un journal
  bavard ne remplisse pas l’eMMC ni ne provoque un OOM global ;
- l’API tourne avec `--max-old-space-size=256` : une entrée `miner.log`
  anormalement grosse ne peut plus faire enfler le tas Node sans limite.

La page Web Réglages utilise un mot de passe haché par scrypt, un cookie
`Secure`, `HttpOnly` et `SameSite=Strict`, et la vérification de l’origine
HTTPS pour les modifications. Les autres pages du cockpit restent réservées
au LAN de confiance ou à un VPN/reverse proxy authentifié. Ne publiez jamais
le port 8080 directement sur Internet. Voir la [configuration HTTPS](RUNBOOK.md#réglages-protégés).

Le lanceur `./start_ui.sh` utilise HTTP sur `127.0.0.1` avec des données et
des identifiants de démonstration. Les trois services de démo écoutent sur
la boucle locale. Le serveur conserve la vérification d’origine et utilise
un état séparé dans `data/demo/`.

## Catalogue d’avatars

Le cockpit liste, installe et met à jour des packs d’avatar
([format](AVATAR_STANDARD.md), [règles du catalogue](AVATAR_CATALOG.md)). Un pack
signé est **de la donnée, pas un installateur** : un manifeste JSON validé par
schéma, des polygones et, éventuellement, des sons WAV. Rien n’y est exécuté, ni
par l’API, ni par l’agent d’écran, et rien ne passe par Compose ou Docker. Cela
reste donc dans la règle « pas d’installateur distant non audité » de
[AGENTS.md](../AGENTS.md) ; le catalogue de l’App Store communautaire, lui,
n’est pas concerné.

- **Sortie réseau.** Une seule requête sortante, `GET` sans cookie ni donnée du
  boîtier, déclenchée par un clic « Vérifier les mises à jour » ou « Installer »
  (jamais automatique). HTTPS obligatoire ; `http://` n’est accepté que sur
  `127.0.0.1`, `localhost` ou `[::1]` avec `NODI_AVATAR_ALLOW_INSECURE_URL=1`
  (démos et tests). Au plus 5 redirections, toutes en HTTPS, délai total de 10 s.
  Tailles plafonnées **pendant la lecture** : index 256 Ko, archive 2 Mio, aperçu
  256 Ko. Une redirection peut viser n’importe quel hôte HTTPS ; son contenu n’est
  jamais renvoyé tel quel (index vérifié par signature, archive et aperçu par
  taille et empreinte signées, voir « Aperçus »).
- **Signature.** L’index est vérifié en Ed25519 (`node:crypto`) sur les octets
  exacts reçus, avec la clé que nomme son `keyId` dans
  `hardware/screen-agent-go/avatar/standard/trusted-keys.json` (copie estampillée,
  une liste : une clé peut tourner avec une mise à jour du logiciel).
  `schemaVersion` inconnu, clé inconnue, signature fausse ou `sequence` inférieure
  à la plus haute déjà vue (conservée dans `.catalog-state.json`) : le catalogue
  entier est refusé, rien n’en est listé, la raison est affichée. La même règle
  de `sequence` s’applique à la copie de l’index relue au démarrage : un ancien
  index validement signé, déposé dans le dossier d’état, n’est pas utilisé. Le
  fichier de clés de l’image Docker appartient à `root` et est en lecture seule :
  le processus `node` ne peut pas le réécrire.
  `NODI_AVATAR_TRUSTED_KEYS` remplace le fichier de clés pour les démos ; il est
  journalisé et appartient à l’opérateur, qui possède déjà l’environnement.
- **Aperçus.** Chaque entrée de l'index porte `previewFile`, `previewSize` et
  `previewSha256` **dans la partie signée**, tous ensemble ou aucun (une entrée
  partielle fait refuser l'index). L'API ne sert une image qu'après avoir
  comparé sa taille (lue en flux, plafond 256 Ko) et son SHA-256 à l'index signé,
  puis lu la signature PNG et l'en-tête IHDR dans les octets (côtés de 1 à
  2048 px) ; elle répond `image/png` avec `X-Content-Type-Options: nosniff`. Un
  aperçu de pack installé ou fourni est comparé à l'index quand celui-ci décrit
  la même version, et passe dans tous les cas les contrôles PNG et de taille.
  `GET /api/avatars/<id>/preview` est anonyme : il ne peut donc pas déclencher de
  téléchargement à volonté. Les téléchargements sont **fusionnés** (une requête
  amont par identifiant, quel que soit le nombre de lecteurs), **plafonnés à 2
  simultanés**, leurs échecs sont **mémorisés 60 s** (pas de nouvelle tentative),
  et les images vérifiées sont gardées dans un cache LRU de 64 entrées rempli en
  arrière-plan après chaque vérification authentifiée du catalogue.
- **Archive.** Taille et SHA-256 sont comparés à l’index avant toute ouverture.
  Le lecteur ZIP est écrit sur `node:zlib` (`services/api/src/avatar-zip.ts`)
  plutôt que d’ajouter une dépendance : l’image de l’API n’en a qu’une et les
  bibliothèques ZIP généralistes ont un long historique de failles zip-slip et de
  bombes. Il ne lit que le répertoire central, n’accepte que *stored* et *deflate*
  et applique les règles du [catalogue §5](AVATAR_CATALOG.md#5-install-rules-for-an-archive) :
  fichiers réguliers seulement, noms `[A-Za-z0-9_][A-Za-z0-9_./-]*` sans `..`,
  doublons (insensibles à la casse) et répertoires refusés, 64 entrées et 4 Mio
  au plus, tailles **déclarées et réelles** vérifiées (la décompression s’arrête
  à la taille annoncée), CRC-32 contrôlé, entrées qui se chevauchent refusées.
  Chaque chemin résolu est revérifié avant écriture (zip-slip).
- **Manifeste.** Validé contre `avatar-pack.schema.json` (copie estampillée, lue
  par un petit validateur de schéma plutôt qu’une copie des règles à la main),
  plus les limites du standard et l’égalité `id`/`version` avec l’index. Les
  références croisées que le schéma n’exprime pas (expressions, bornes des
  polygones) sont vérifiées par l’agent d’écran, qui garde l’ancien visage s’il
  refuse un pack. Une version inférieure ou égale à celle déjà disponible est
  refusée.
- **Dossier partagé.** `/var/lib/nodi/avatars` est un montage lié de l’hôte, créé
  par `scripts/init.sh` en `0755`, propriétaire UID 1000 (l’utilisateur `node` du
  conteneur API). Les packs sont en `0755`/`0644` quel que soit l’umask : l’agent
  d’écran (utilisateur `nodi-screen`, `ProtectSystem=strict`) les **lit** sans
  aucun droit d’écriture, donc compromettre l’agent ne permet pas de modifier un
  pack. L’installation extrait dans un dossier temporaire du même dossier puis
  renomme ; l’ancienne version reste en place jusqu’à ce que la nouvelle y soit.
  Les fichiers d’état sont en `0600`. Le dossier étant partagé, l’agent d’écran
  n’y lit rien sans l’avoir contrôlé : chaque entrée (dossier du pack compris) est
  examinée par `Lstat` et doit être un fichier ordinaire ou un vrai dossier, sans
  lien symbolique, périphérique ni FIFO (une FIFO nommée `avatar.json` bloquerait
  sinon la boucle principale), et la lecture est confinée au dossier par
  `os.OpenRoot`. Un pack refusé laisse l’ancien visage à l’écran.
- **Modifications.** `POST /api/settings/avatars/check`, `…/install` et
  `DELETE /api/settings/avatars/<id>` exigent la session des réglages (mot de
  passe, cookie, origine HTTPS), comme tout changement de réglage. Le cookie est
  limité à `/api/settings`, et l’écouteur local du LCD (exactement
  `/api/settings`) ne peut pas les atteindre. Le choix de l’avatar passe par
  `PATCH /api/settings` et n’accepte qu’un identifiant installé ou fourni. La
  liste et les aperçus sont lisibles comme le reste du cockpit.
- **Journaux.** Identifiants, versions et motifs de refus uniquement.
- **Limite connue.** Il n’y a pas de liste de révocation : un pack défectueux se
  corrige par une version supérieure, une clé compromise par une nouvelle clé
  dans une mise à jour du logiciel.

## Chaîne de dépendances

Bitcoin Core 32.1 est téléchargé depuis `bitcoincore.org` et son archive est
vérifiée par SHA-256 pour ARM64 et AMD64. Les sommes sont issues du fichier
officiel [SHA256SUMS](https://bitcoincore.org/bin/bitcoin-core-32.1/SHA256SUMS).

Le mineur utilise [pooler/cpuminer](https://github.com/pooler/cpuminer) au
commit `8da0556cec32819d967734527a8e0f1d8efb0671`. Il est compilé pendant le build ;
aucun ancien binaire NOD-I opaque n’est copié. Sa licence GPL-2.0 est embarquée
dans l’image finale.

Les images de base et dépendances npm sont épinglées à une version, mais pas
encore à un digest de contenu. Une release candidate devra pinner les digests,
publier une SBOM et faire vérifier les builds par CI.

## Menaces et réponses

| Menace | Réponse MVP | Risque restant |
|---|---|---|
| vol du secret RPC | réseau privé, `.env` mode 0600, secret aléatoire | accès root au boîtier |
| app malveillante | manifeste, source épinglée, vote, revue manuelle | sandbox de packaging future |
| faux votes | hachage et déduplication locale | identité non authentifiée/Sybil |
| surchauffe minage | 1 thread, seuil 75 °C, pause automatique | capteur absent ou mal monté |
| corruption store | écriture atomique, échec fermé | sauvegarde opérateur requise |
| épuisement disque | prune 100000 MiB, métriques disque, journaux plafonnés | pas encore d’alerte prédictive |
| journal qui remplit l’eMMC | rotation Docker 10 Mo × 3, journald 200 Mo, `miner.log` plafonné | pas de supervision de l’espace restant |
| catalogue d’avatars falsifié ou rejoué | signature Ed25519, `sequence` monotone, empreinte de l’archive | clé de signature compromise (nouvelle clé par mise à jour) |
| archive d’avatar piégée (zip-slip, bombe, symlink) | lecteur ZIP strict, tailles réelles plafonnées, écriture dans un dossier temporaire | aucun connu |
| aperçu d’avatar falsifié, ou téléchargements amont provoqués par des lecteurs anonymes | taille et SHA-256 signés, PNG/IHDR relus, requêtes fusionnées, 2 téléchargements au plus, échecs mémorisés | aucun connu |
| dossier d’avatars piégé (lien symbolique, FIFO) | `Lstat` + fichiers ordinaires seulement, lecture confinée par `os.OpenRoot` | un pack remplacé par un autre pack ordinaire du même dossier |
| lien avatar : capture et rejeu, saturation de connexions, adresse publique | horodatage + HMAC, refus d’un couple déjà vu, 16 connexions, adresse privée imposée | un rejeu dans la même seconde d’un message identique légitime est refusé aussi |
| pack valide mais invalide pour l’écran | l’agent garde l’ancien visage et journalise une fois | visage inchangé jusqu’à correction |
| RPC lent pendant la validation | timeout 15 s puis dernier état connu marqué `stale` | un RPC bloqué reste invisible au-delà de 5 min |

## Signaler une faille

N’ouvrez pas immédiatement une issue publique avec un secret ou un exploit
opérationnel. Utilisez les GitHub Security Advisories du dépôt, puis fournissez
la version, l’architecture, l’impact et une reproduction minimale expurgée.
